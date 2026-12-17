/*
Copyright 2023 The KubeStellar Authors.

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

package cmd

import (
	"github.com/spf13/pflag"
	"time"

	ksopts "github.com/kubestellar/kubestellar/options"
)

const (
	defaultConcurrency = 4
)

type TransportOptions struct {
	Concurrency            int
	WdsClientOptions       *ksopts.ClientOptions
	TransportClientOptions *ksopts.ClientOptions
	MaxSizeWrapped         int
	MaxNumWrapped          int
	WdsName                string
	ResyncPeriod           time.Duration
	ksopts.ProcessOptions
}

func NewTransportOptions() *TransportOptions {
	maxSizeWrapped := 500 * 1024
	return &TransportOptions{
		Concurrency:            defaultConcurrency,
		ResyncPeriod:           2 * time.Minute,
		WdsClientOptions:       ksopts.NewClientOptions[*pflag.FlagSet]("wds", "accessing the WDS"),
		TransportClientOptions: ksopts.NewClientOptions[*pflag.FlagSet]("transport", "accessing the ITS"),
		MaxNumWrapped:          maxSizeWrapped,
		MaxSizeWrapped:         maxSizeWrapped,
		ProcessOptions: ksopts.ProcessOptions{
			MetricsBindAddr: ":8090",
			PProfBindAddr:   ":8092",
		},
	}
}

func (options *TransportOptions) AddFlags(fs *pflag.FlagSet) {
	fs.IntVar(&options.Concurrency, "concurrency", options.Concurrency, "number of concurrent workers to run in parallel")
	options.WdsClientOptions.AddFlags(fs)
	options.TransportClientOptions.AddFlags(fs)
	fs.IntVar(&options.MaxSizeWrapped, "max-size-wrapped", options.MaxSizeWrapped, "Max size of the wrapped object in bytes")
	fs.IntVar(&options.MaxNumWrapped, "max-num-wrapped", options.MaxNumWrapped, "Max number of objects inside the wrapped object")
	fs.StringVar(&options.WdsName, "wds-name", options.WdsName, "name of the wds to connect to. name should be unique")
	fs.DurationVar(&options.ResyncPeriod, "resync-period", options.ResyncPeriod, "Period at which every Binding is re-synced with forced re-propagation of its wrapped objects. Bounds edge drift reconciliation time. Set to 0 to disable.")
	options.ProcessOptions.AddToFlags(fs)
}
