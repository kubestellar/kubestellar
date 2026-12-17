/*
Copyright 2024 The KubeStellar Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package status

import (
	"context"
	"fmt"
	"sync"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	machtypes "k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/tools/cache"
	"k8s.io/klog/v2"

	"github.com/kubestellar/kubestellar/api/control/v1alpha1"
	"github.com/kubestellar/kubestellar/pkg/abstract"
	"github.com/kubestellar/kubestellar/pkg/binding"
	controllisters "github.com/kubestellar/kubestellar/pkg/generated/listers/control/v1alpha1"
	"github.com/kubestellar/kubestellar/pkg/util"
)

type CombinedStatusResolver interface {
	// CompareCombinedStatus compares the given CombinedStatus object with the
	// one associated with the given binding name and workload object identifier.
	// If the in-memory state differs from the given object, the function returns
	// the up-to-date CombinedStatus object. Otherwise, nil.
	CompareCombinedStatus(bindingName string, objectIdentifier util.ObjectIdentifier,
		combinedStatus *v1alpha1.CombinedStatus) *v1alpha1.CombinedStatus

	// NoteBindingResolution notes a binding resolution for status collection.
	//
	// 1. If `deleted` is true, the passed bindingResolution is guaranteed not to
	// be used, and the associated combinedstatus resolutions are removed from
	// memory. The latter is also done if a resolution no longer requires status
	// collection.
	//
	// 2. Excessive combinedstatus resolutions are removed if they are no
	// longer associated with the binding.
	//
	// 3. For every workload object associated with one or more
	// statuscollectors, a combinedstatus resolution is created/updated.
	// The update may involve adding or removing statuscollectors, and changing
	// the set of destinations associated with the binding.
	//
	// The function uses the workstatus-indexer and statuscollector-lister to update
	// internal state.
	//
	// The returned set contains the identifiers of combinedstatus objects
	// that should be queued for syncing.
	NoteBindingResolution(ctx context.Context, bindingName string, bindingResolution binding.Resolution, deleted bool,
		workStatusIndexer cache.Indexer,
		statusCollectorLister controllisters.StatusCollectorLister) sets.Set[util.ObjectIdentifier]

	// NoteStatusCollector notes a statuscollector's spec.
	// The statuscollector is cached on the resolver's level, and is updated
	// for every resolution it is involved with. The statuscollector is assumed
	// to be valid and immutable.
	//
	// If `deleted` is true, only the statuscollector's name is expected to be
	// valid, and the statuscollector is removed from the cache.
	//
	// The function uses the workstatus indexer to update internal state.
	//
	// The returned two sets identify combinedstatus objects and binding objects
	// that should be queued for syncing, respectively.
	NoteStatusCollector(ctx context.Context, statusCollector *v1alpha1.StatusCollector, deleted bool,
		workStatusIndexer cache.Indexer,
	) (sets.Set[util.ObjectIdentifier], sets.Set[string])

	// NoteWorkStatus notes a workstatus in the combinedstatus resolutions
	// associated with its source workload object.
	//
	// The returned set contains the identifiers of combinedstatus objects
	// that should be queued for syncing.
	NoteWorkStatus(ctx context.Context, workStatus *workStatus) sets.Set[util.ObjectIdentifier]

	// ResolutionExists returns true if a combinedstatus resolution is
	// associated with the given name. The name is expected to follow the
	// formatting specified in the API.
	// The function returns a tuple of:
	//
	// - The associated binding's name, if the resolution exists.
	//
	// - The workload object identifier, if the resolution exists.
	//
	// - A boolean indicating whether the resolution exists.
	//
	// The returned pointers are expected to be read-only.
	ResolutionExists(name string) (string, util.ObjectIdentifier, bool)

	// MissingStatusCollectors returns a slice of StatusCollector object name(s)
	// that are required by a binding but do not exist.
	//
	// The returned slice is sorted.
	//
	// The returned slice can be mutated and MissingStatusCollectors doesn't touch the slice after returning.
	MissingStatusCollectors(bindingName string) []string
}

// NewCombinedStatusResolver creates a new CombinedStatusResolver.
func NewCombinedStatusResolver(celEvaluator *celEvaluator,
	wdsListers util.ConcurrentMap[schema.GroupVersionResource, cache.GenericLister]) CombinedStatusResolver {
	return &combinedStatusResolver{
		celEvaluator:              celEvaluator,
		wdsListers:                wdsListers,
		bindingNameToResolutions:  make(map[string]map[util.ObjectIdentifier]*combinedStatusResolution),
		resolutionNameToKey:       make(map[string]resolutionKey),
		statusCollectorNameToSpec: make(map[string]*v1alpha1.StatusCollectorSpec),
	}
}

// resolutionKey is a key used to identify a combinedstatus resolution.
// It consists of a binding name and a workload object identifier.
type resolutionKey struct {
	bindingName            string
	sourceObjectIdentifier util.ObjectIdentifier
}

type combinedStatusResolver struct {
	celEvaluator *celEvaluator
	wdsListers   util.ConcurrentMap[schema.GroupVersionResource, cache.GenericLister]

	sync.RWMutex

	// bindingNameToResolutions is a map, where
	// each entry's key is the name of a binding and
	// each entry's value is a collection of combinedstatus resolutions for all workload objects that are covered by the binding, organized in a map
	bindingNameToResolutions map[string]map[util.ObjectIdentifier]*combinedStatusResolution
	// resolutionNameToKey is a map of resolution names to their keys.
	resolutionNameToKey map[string]resolutionKey
	// statusCollectorNameToSpec is a map of statuscollector names to their
	// specs. This serves as a cache that is the source of truth for
	// statuscollectors that are used in the combinedstatus resolutions.
	// Users of this map are expected not to mutate mapped values.
	statusCollectorNameToSpec map[string]*v1alpha1.StatusCollectorSpec
}

// CompareCombinedStatus compares the given CombinedStatus object with the
// one associated with the given binding name and workload object identifier.
// If the in-memory state differs from the given object, the function returns
// the up-to-date CombinedStatus object. Otherwise, nil.
func (c *combinedStatusResolver) CompareCombinedStatus(bindingName string,
	objectIdentifier util.ObjectIdentifier, combinedStatus *v1alpha1.CombinedStatus) *v1alpha1.CombinedStatus {
	c.RLock()
	defer c.RUnlock()

	if resolutions, exists := c.bindingNameToResolutions[bindingName]; exists {
		if resolution, exists := resolutions[objectIdentifier]; exists {
			return resolution.compareCombinedStatus(combinedStatus, bindingName, objectIdentifier)
		}
	}

	return nil
}

// NoteBindingResolution notes a binding resolution for status collection.
//
// 1. If `deleted` is true, the passed bindingResolution is guaranteed not to
// be used, and the associated combinedstatus resolutions are removed from
// memory. The latter is also done if a resolution no longer requires status
// collection.
//
// 2. Excessive combinedstatus resolutions are removed if they are no
// longer associated with the binding.
//
// 3. For every workload object associated with one or more
// statuscollectors, a combinedstatus resolution is created/updated.
// The update may involve adding or removing statuscollectors, and changing
// the set of destinations associated with the binding.
//
// The function uses the workstatus-indexer and statuscollector-lister to update
// internal state.
//
// The returned set contains the identifiers of combinedstatus objects
// that should be queued for syncing.
func (c *combinedStatusResolver) NoteBindingResolution(ctx context.Context, bindingName string, bindingResolution binding.Resolution,
	deleted bool, workStatusIndexer cache.Indexer,
	statusCollectorLister controllisters.StatusCollectorLister) sets.Set[util.ObjectIdentifier] {
	logger := klog.FromContext(ctx)
	c.Lock()
	defer c.Unlock()

	combinedStatusIdentifiersToQueue := sets.New[util.ObjectIdentifier]()
	workloadIdentifiersToEvaluate := sets.New[util.ObjectIdentifier]()

	// (1)
	if deleted {
		logger.V(3).Info("Deleting CombinedStatus resolutions for Binding", "name", bindingName)
		return c.deleteResolutionsForBindingWriteLocked(bindingName)
	} else {
		logger.V(3).Info("Noting non-deleted resolutions for Binding", "name", bindingName, "bindingResolution", bindingResolution)
	}

	destinationsSet := bindingResolution.GetDestinations()
	workloadRefs := bindingResolution.GetWorkload()
	policyUID := bindingResolution.GetPolicyUID()

	// if the binding resolution is not yet noted - create a new entry
	objectIdentifierToResolution, exists := c.bindingNameToResolutions[bindingName]
	if !exists {
		logger.V(3).Info("Introducing CombinedStatus resolutions for Binding", "name", bindingName)
		objectIdentifierToResolution = make(map[util.ObjectIdentifier]*combinedStatusResolution,
			workloadRefs.Length())
		c.bindingNameToResolutions[bindingName] = objectIdentifierToResolution
	}

	// (2) remove excessive combinedstatus resolutions of objects that are no longer
	// associated with the binding resolution
	for objectIdentifier, resolution := range objectIdentifierToResolution {
		if _, exists := workloadRefs.Get(objectIdentifier); !exists {
			logger.V(3).Info("Deleting obsolete CombinedStatus resolution", "binding", bindingName, "objectId", objectIdentifier)
			combinedStatusIdentifiersToQueue.Insert(util.IdentifierForCombinedStatus(resolution.getName(),
				objectIdentifier.ObjectName.Namespace))
			delete(objectIdentifierToResolution, objectIdentifier)
			delete(c.resolutionNameToKey, resolution.getName())
		}
	}

	// (~2+3) create/update combinedstatus resolutions for every object that requires status collection,
	// and delete resolutions that are no longer required
	workloadRefs.Iterate2(func(objectIdentifier util.ObjectIdentifier, objectData binding.ObjectData) error {

		csResolution, exists := objectIdentifierToResolution[objectIdentifier]
		if len(objectData.Modulation.StatusCollectors) == 0 {
			if exists { // associated resolution is no longer required
				logger.V(3).Info("Deleting zero-collector CombinedStatus resolution", "binding", bindingName, "objectId", objectIdentifier)
				combinedStatusIdentifiersToQueue.Insert(util.IdentifierForCombinedStatus(csResolution.getName(),
					objectIdentifier.ObjectName.Namespace))

				delete(objectIdentifierToResolution, objectIdentifier)
				delete(c.resolutionNameToKey, csResolution.getName())
			}

			return nil
		}

		// create resolution entry if missing
		if !exists {
			logger.V(3).Info("Introducing CombinedStatus resolution", "binding", bindingName, "objectId", objectIdentifier)
			csResolution = &combinedStatusResolution{
				Name:                      getCombinedStatusName(policyUID, objectData.UID),
				workloadObjectUID:         machtypes.UID(objectData.UID),
				StatusCollectorNameToData: make(map[string]*statusCollectorData),
			}
			objectIdentifierToResolution[objectIdentifier] = csResolution
			c.resolutionNameToKey[csResolution.getName()] = resolutionKey{bindingName, objectIdentifier}
		}

		// update statuscollectors
		removedCollectors, addedCollectors := csResolution.setStatusCollectors(c.statusCollectorNameToSpecFromCache(objectData.Modulation.StatusCollectors))

		// update destinations
		removedDestinations, newDestinationsSet := csResolution.setCollectionDestinations(destinationsSet)

		logger.V(5).Info("Updating CombinedStatus resolution", "binding", bindingName, "objectId", objectIdentifier,
			"introduced", !exists,
			"removedCollectors", removedCollectors, "addedCollectors", addedCollectors,
			"removedDestinations", removedDestinations, "newDestinationsSet", newDestinationsSet)

		// should queue the combinedstatus object for syncing if lost collectors / destinations
		if removedCollectors || removedDestinations || !exists {
			combinedStatusIdentifiersToQueue.Insert(util.IdentifierForCombinedStatus(csResolution.getName(),
				objectIdentifier.ObjectName.Namespace))
		}

		// should evaluate workstatuses if added/updated collectors or added destinations
		if addedCollectors || len(newDestinationsSet) > 0 {
			workloadIdentifiersToEvaluate.Insert(objectIdentifier) // TODO: this can be optimized through tightening
		}
		return nil
	})

	// evaluate workstatuses associated with members of workloadIdentifiersToEvaluate and return the combinedstatus
	// identifiers that should be queued for syncing
	dueToEvaluation := c.evaluateWorkStatusesPerBindingReadLocked(ctx, bindingName,
		workloadIdentifiersToEvaluate, destinationsSet, workStatusIndexer)
	logger.V(5).Info("After evaluateWorkStatusesPerBindingReadLocked", "binding", bindingName,
		"workloadIdentifiersToEvaluate", util.K8sSet4Log(workloadIdentifiersToEvaluate),
		"dueToEvaluation", util.K8sSet4Log(dueToEvaluation))
	return combinedStatusIdentifiersToQueue.Union(dueToEvaluation)
}

// deleteResolutionsForBindingWriteLocked deletes all combinedstatus resolutions associated with the given binding name.
// The method returns the identifiers of combinedstatus objects that should be queued for syncing (deletion).
// The method is expected to be called with the write lock held.
func (c *combinedStatusResolver) deleteResolutionsForBindingWriteLocked(bindingName string) sets.Set[util.ObjectIdentifier] {
	combinedStatusIdentifiersToQueue := sets.New[util.ObjectIdentifier]()

	resolutions, exists := c.bindingNameToResolutions[bindingName]
	if !exists {
		return combinedStatusIdentifiersToQueue
	}

	for sourceObjIdentifier, resolution := range resolutions {
		combinedStatusIdentifiersToQueue.Insert(util.IdentifierForCombinedStatus(resolution.getName(),
			sourceObjIdentifier.ObjectName.Namespace))
		delete(c.resolutionNameToKey, resolution.getName())
	}

	delete(c.bindingNameToResolutions, bindingName)

	return combinedStatusIdentifiersToQueue
}

// NoteWorkStatus notes a workstatus in the combinedstatus resolutions
// associated with its source workload object.
//
// If the workstatus's status field is nil, the workstatus is removed from
// resolutions it affects.
//
// The returned set contains the identifiers of combinedstatus objects
// that should be queued for syncing.
// Errors fetching content or evaluating a workstatus are logged and
// that binding is skipped; other bindings are still processed.
func (c *combinedStatusResolver) NoteWorkStatus(ctx context.Context, workStatus *workStatus) sets.Set[util.ObjectIdentifier] {
	c.RLock()
	defer c.RUnlock()
	logger := klog.FromContext(ctx)

	combinedStatusIdentifiersToQueue := sets.New[util.ObjectIdentifier]()

	// update resolutions sensitive to the workstatus
	for bindingName, resolutions := range c.bindingNameToResolutions {
		resolution, exists := resolutions[workStatus.SourceObjectIdentifier]
		logger.V(5).Info("Considering bindingResolution", "workStatusRef", workStatus.workStatusRef, "statusLen", len(workStatus.status), "bindingName", bindingName, "resolution", resolution, "exists", exists)
		if !exists {
			continue
		}

		content, err := getCombinedContentMap(c.wdsListers, workStatus, resolution)
		if err != nil {
			logger.Error(err, "Failed to get combined content map",
				"bindingName", bindingName, "workStatusRef", workStatus.workStatusRef,
				"sourceObjectID", workStatus.SourceObjectIdentifier)
			continue
		}

		updated, evalErr := resolution.evaluateWorkStatus(ctx, c.celEvaluator, workStatus.SourceObjectIdentifier, bindingName, workStatus.WECName, content)
		if evalErr != nil {
			logger.Error(evalErr, "Error evaluating workstatus",
				"bindingName", bindingName, "workStatusRef", workStatus.workStatusRef,
				"wecName", workStatus.WECName, "sourceObjectID", workStatus.SourceObjectIdentifier)
		}
		if updated {
			combinedStatusIdentifiersToQueue.Insert(util.IdentifierForCombinedStatus(resolution.getName(),
				workStatus.SourceObjectIdentifier.ObjectName.Namespace))
		} else {
			logger.V(5).Info("No change for combinedStatusResolution", "workStatusRef", workStatus.workStatusRef, "bindingName", bindingName)
		}
	}
	logger.V(5).Info("Done considering bindingResolutions", "workStatusRef", workStatus.workStatusRef, "statusLen", len(workStatus.status), "count", len(c.bindingNameToResolutions))

	return combinedStatusIdentifiersToQueue
}

// NoteStatusCollector notes a statuscollector's spec.
// The statuscollector is cached on the resolver's level, and is updated
// for every resolution it is involved with. The statuscollector is assumed
// to be valid and immutable.
//
// If `deleted` is true, only the statuscollector's name is expected to be
// valid, and the statuscollector is removed from the cache.
//
// The function uses the workstatus indexer to update internal state.
//
// The returned two sets identify combinedstatus objects and binding objects
// that should be queued for syncing, respectively.
func (c *combinedStatusResolver) NoteStatusCollector(
	ctx context.Context, statusCollector *v1alpha1.StatusCollector, deleted bool, workStatusIndexer cache.Indexer,
) (sets.Set[util.ObjectIdentifier], sets.Set[string]) {
	logger := klog.FromContext(ctx)
	c.Lock()
	defer c.Unlock()

	currentSpec := c.statusCollectorNameToSpec[statusCollector.Name]
	if !deleted && currentSpec != nil && statusCollectorSpecsMatch(currentSpec, &statusCollector.Spec) {
		logger.V(5).Info("No change in StatusCollector", "name", statusCollector.Name)
		return nil, nil // already cached and the spec has not changed
	}
	logger.V(5).Info("Noting StatusCollector", "name", statusCollector.Name, "numBindings", len(c.bindingNameToResolutions), "deleted", deleted)

	combinedStatusIdentifiersToQueue := sets.New[util.ObjectIdentifier]()
	bindingNamesToQueue := sets.New[string]()
	// update resolutions that use the statuscollector
	// this call cannot add an association that was not already present.
	// if deleted, the association is removed.
	for bindingName, resolutions := range c.bindingNameToResolutions {
		logger.V(5).Info("Considering Binding", "statusCollectorName", statusCollector.Name, "bindingName", bindingName, "numResolutions", len(resolutions))
		for workloadObjectIdentifier, resolution := range resolutions {
			if deleted {
				if resolution.noteStatusCollectorAbsence(statusCollector.Name) {
					combinedStatusIdentifiersToQueue.Insert(util.IdentifierForCombinedStatus(resolution.getName(),
						workloadObjectIdentifier.ObjectName.Namespace))
					bindingNamesToQueue.Insert(bindingName)
				}
				continue
			}

			if resolution.updateStatusCollector(statusCollector.Name, &statusCollector.Spec) { // true if changed
				// evaluate ALL workstatuses associated with the (binding, workload object) pair
				combinedStatusIdentifiersToQueue.Insert(c.evaluateWorkStatusesPerBindingReadLocked(ctx, bindingName,
					sets.New(workloadObjectIdentifier), resolution.CollectionDestinations,
					workStatusIndexer).UnsortedList()...)
				bindingNamesToQueue.Insert(bindingName)
			}
		}
	}

	if !deleted {
		c.statusCollectorNameToSpec[statusCollector.Name] = &statusCollector.Spec // readonly
	} else {
		delete(c.statusCollectorNameToSpec, statusCollector.Name)
	}

	return combinedStatusIdentifiersToQueue, bindingNamesToQueue
}

// ResolutionExists returns true if a combinedstatus resolution is
// associated with the given name. The name is expected to follow the
// formatting specified in the API.
// The function returns a tuple of:
//
// - The associated binding's name, if the resolution exists.
//
// - The workload object identifier, if the resolution exists.
//
// - A boolean indicating whether the resolution exists.
//
// The returned pointers are expected to be read-only.
func (c *combinedStatusResolver) ResolutionExists(name string) (string, util.ObjectIdentifier, bool) {
	c.RLock()
	defer c.RUnlock()

	key, exists := c.resolutionNameToKey[name]
	if !exists {
		return "", util.ObjectIdentifier{}, false
	}

	return key.bindingName, key.sourceObjectIdentifier, true
}

// MissingStatusCollectors returns a slice of StatusCollector object name(s)
// that are required by a binding but do not exist.
//
// The returned slice is sorted.
//
// The returned slice can be mutated and MissingStatusCollectors doesn't touch the slice after returning.
func (c *combinedStatusResolver) MissingStatusCollectors(bindingName string) []string {
	c.RWMutex.Lock()
	defer c.RWMutex.Unlock()

	nameSet := sets.New[string]()
	for _, combinedStatusResolution := range c.bindingNameToResolutions[bindingName] {
		for name, data := range combinedStatusResolution.StatusCollectorNameToData {
			if data == nil {
				nameSet.Insert(name)
			}
		}
	}
	nameList := sets.List(nameSet)
	return nameList
}

// evaluateWorkStatusesPerBindingReadLocked evaluates workstatuses associated
// with the given workload identifiers and destinations.
// The returned set contains the identifiers of combinedstatus objects that
// should be queued for syncing.
// The method is expected to be called with the read lock held.
func (c *combinedStatusResolver) evaluateWorkStatusesPerBindingReadLocked(ctx context.Context, bindingName string,
	workloadObjIdentifiersToEvaluate sets.Set[util.ObjectIdentifier], destinations sets.Set[string],
	workStatusIndexer cache.Indexer) sets.Set[util.ObjectIdentifier] {
	combinedStatusesToQueue := sets.Set[util.ObjectIdentifier]{}
	logger := klog.FromContext(ctx)

	for workloadObjIdentifier := range workloadObjIdentifiersToEvaluate {
		for destination := range destinations {
			// fetch workstatus
			indexKey := util.KeyFromSourceRefAndWecName(util.SourceRefFromObjectIdentifier(workloadObjIdentifier),
				destination)

			objs, err := workStatusIndexer.ByIndex(workStatusIdentificationIndexKey, indexKey) // one obj expected
			if err != nil {
				utilruntime.HandleErrorWithContext(ctx, err, "failed to get workstatus", "indexKey", indexKey)
				continue
			}
			var workStat *workStatus

			if len(objs) == 0 {
				// A WorkStatus object can be missing for any of several reasons.
				// It might not have been created yet.
				// The workload object might have been recently deleted or retracted from the WEC.
				logger.V(3).Info("Found no WorkStatus object, using blank", "binding", bindingName,
					"workloadObjIdentifier", workloadObjIdentifier, "destination", destination)
				workStat = &workStatus{
					workStatusRef: workStatusRef{
						Name:                   "",
						WECName:                destination,
						SourceObjectIdentifier: workloadObjIdentifier,
					},
				}
			} else {
				if len(objs) > 1 {
					logger.V(3).Info("Found more than one WorkStatus object, using the first", "binding", bindingName,
						"workloadObjIdentifier", workloadObjIdentifier, "destination", destination)
				}
				runtimeObj, ok := objs[0].(runtime.Object)
				if !ok {
					utilruntime.HandleErrorWithContext(ctx, nil, "value does not implement runtime.Object", "type", fmt.Sprintf("%T", objs[0]))
					workStat = &workStatus{
						workStatusRef: workStatusRef{
							Name:                   "",
							WECName:                destination,
							SourceObjectIdentifier: workloadObjIdentifier,
						},
					}
				} else {
					workStat, err = runtimeObjectToWorkStatus(runtimeObj)
					if err != nil {
						utilruntime.HandleErrorWithContext(ctx, err, "failed to convert runtime.Object to workStatus")
						workStat = &workStatus{
							workStatusRef: workStatusRef{
								Name:                   "",
								WECName:                destination,
								SourceObjectIdentifier: workloadObjIdentifier,
							},
						}
					}
				}
			}

			csResolution := c.bindingNameToResolutions[bindingName][workStat.SourceObjectIdentifier]
			content, err := getCombinedContentMap(c.wdsListers, workStat, csResolution)
			if err != nil {
				logger.Error(err, "Failed to get combined content map",
					"bindingName", bindingName, "workloadObjectID", workloadObjIdentifier, "destination", destination)
				continue
			}

			// evaluate workstatus
			updated, evalErr := csResolution.evaluateWorkStatus(ctx, c.celEvaluator, workloadObjIdentifier, bindingName, workStat.WECName, content)
			if evalErr != nil {
				logger.Error(evalErr, "Error evaluating workstatus",
					"bindingName", bindingName, "workloadObjectID", workloadObjIdentifier, "destination", destination)
			}
			if updated {
				combinedStatusesToQueue.Insert(util.IdentifierForCombinedStatus(csResolution.getName(),
					workloadObjIdentifier.ObjectName.Namespace))
			}
		}
	}

	return combinedStatusesToQueue
}

func statusCollectorSpecsMatch(spec1, spec2 *v1alpha1.StatusCollectorSpec) bool {
	if spec1.Limit != spec2.Limit {
		return false
	}

	// compare string pointers
	if !expressionPtrsEqual(spec1.Filter, spec2.Filter) {
		return false
	}

	// check clauses lengths
	if len(spec1.GroupBy) != len(spec2.GroupBy) ||
		len(spec1.CombinedFields) != len(spec2.CombinedFields) ||
		len(spec1.Select) != len(spec2.Select) {
		return false
	}
	// compare contents: all names of expressions must common, and their expressions must be equal.
	// select-clause first since groupBy and combinedFields would be empty if select is not
	selectClauseMap := namedExpressionSliceToMap(spec1.Select)
	for _, ne := range spec2.Select {
		if expr, ok := selectClauseMap[ne.Name]; !ok || expr != ne.Def {
			return false
		}
	}

	groupByMap := namedExpressionSliceToMap(spec1.GroupBy)
	for _, ne := range spec2.GroupBy {
		if expr, ok := groupByMap[ne.Name]; !ok || expr != ne.Def {
			return false
		}
	}

	combinedFieldsMap := abstract.SliceToPrimitiveMap(spec1.CombinedFields,
		func(na v1alpha1.NamedAggregator) string { return na.Name },
		func(na v1alpha1.NamedAggregator) v1alpha1.NamedAggregator { return na })
	for _, na := range spec2.CombinedFields {
		if aggregator, ok := combinedFieldsMap[na.Name]; !ok ||
			aggregator.Type != na.Type || !expressionPtrsEqual(aggregator.Subject, na.Subject) {
			return false
		}
	}

	return true
}

func (c *combinedStatusResolver) statusCollectorNameToSpecFromCache(names sets.Set[string]) map[string]*v1alpha1.StatusCollectorSpec {
	result := make(map[string]*v1alpha1.StatusCollectorSpec, len(names))
	for name := range names {
		result[name] = c.statusCollectorNameToSpec[name]
	}
	return result
}

// namedExpressionSliceToMap converts a slice of NamedExpressions to a map,
// where the key is the name of the expression and the value is the expression
// itself.
func namedExpressionSliceToMap(slice []v1alpha1.NamedExpression) map[string]v1alpha1.Expression {
	result := make(map[string]v1alpha1.Expression, len(slice))
	for _, ne := range slice {
		result[ne.Name] = ne.Def
	}

	return result
}

func expressionPtrsEqual(e1, e2 *v1alpha1.Expression) bool {
	return e1 == nil && e2 == nil || e1 != nil && e2 != nil && *e1 == *e2
}
