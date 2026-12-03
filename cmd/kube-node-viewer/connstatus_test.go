/*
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

package main

import (
	"testing"

	"github.com/staffops/kube-node-viewer/pkg/client"
	"github.com/staffops/kube-node-viewer/pkg/model"
)

// fix-unable-to-connect R4: the controller's classification reaches the
// model.
func TestConnStatusPassesTheClassification(t *testing.T) {
	in := client.Status{Synced: false, PodsSynced: true, Err: "raw", Kind: model.ConnErrPlugin, Reason: "plugin x not installed", Resource: "nodes"}
	got := connStatus(func() client.Status { return in })()
	want := model.ConnStatus{Synced: false, PodsSynced: true, Err: "raw", Kind: model.ConnErrPlugin, Reason: "plugin x not installed", Resource: "nodes"}
	if got != want {
		t.Errorf("connStatus = %+v, want %+v", got, want)
	}
}
