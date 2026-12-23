// Copyright 2026-present Orbit Contributors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	orbitdiscovery "github.com/orbit-projects/orbit-discovery-go/discovery"
	discoverywire "github.com/orbit-projects/orbit-discovery-go/v1"
	"github.com/orbit-projects/orbit-kubernetes-go/internal/kubernetes"
	"github.com/orbit-projects/orbit-kubernetes-go/internal/plugin"
	"github.com/orbit-projects/orbit-kubernetes-go/internal/wire"
	"google.golang.org/grpc"
	grpcmetadata "google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/anypb"
)

func TestProcessPluginRunsAgainstLocalHostAndKubernetesFakes(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/endpointslices") {
			http.NotFound(w, r)
			return
		}
		ready := true
		port := int32(8080)
		protocol := corev1.ProtocolTCP
		payload := &discoveryv1.EndpointSliceList{TypeMeta: metav1.TypeMeta{
			APIVersion: "discovery.k8s.io/v1", Kind: "EndpointSliceList",
		}, Items: []discoveryv1.EndpointSlice{{
			ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Labels: map[string]string{
				"kubernetes.io/service-name": "catalog",
			}},
			AddressType: discoveryv1.AddressTypeIPv4,
			Ports:       []discoveryv1.EndpointPort{{Name: ptr("http"), Port: &port, Protocol: &protocol}},
			Endpoints: []discoveryv1.Endpoint{{Addresses: []string{"10.0.0.2"},
				Conditions: discoveryv1.EndpointConditions{Ready: &ready}}},
		}}}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer api.Close()

	kubeconfig := t.TempDir() + "/kubeconfig.yaml"
	contents := fmt.Sprintf("apiVersion: v1\nkind: Config\nclusters:\n- name: local\n  cluster:\n    server: %s\ncontexts:\n- name: local\n  context:\n    cluster: local\n    user: local\ncurrent-context: local\nusers:\n- name: local\n  user: {}\n", api.URL)
	if err := os.WriteFile(kubeconfig, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	secret := strings.Repeat("ab", 32)
	configuration, err := json.Marshal(map[string]any{
		"kubeconfig": kubeconfig, "namespace": "apps", "port_name": "http", "cache_ttl_ms": 30_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	host := &fakeProcessHost{token: secret, configuration: configuration, done: make(chan error, 1)}
	wire.RegisterProcessPluginServer(server, host)
	go func() { _ = server.Serve(listener) }()
	defer server.Stop()

	bootstrap, err := json.Marshal(map[string]any{
		"endpoint": listener.Addr().String(), "token": secret,
		"metadata": map[string]any{
			"id": "orbit-kubernetes-go", "name": "orbit-kubernetes-go", "version": "0.1.0",
			"api_version": "1.0.0", "capabilities": []string{"orbit.discovery"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- plugin.Run(ctx, strings.NewReader(string(bootstrap)+"\n"), &kubernetes.Handler{})
	}()
	select {
	case err := <-host.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("fake process host did not finish the conformance exchange")
	}
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("plugin exited with error: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("plugin did not stop after host shutdown")
	}
}

type fakeProcessHost struct {
	wire.UnimplementedProcessPluginServer
	token         string
	configuration []byte
	done          chan error
}

func (h *fakeProcessHost) Connect(stream wire.ProcessPlugin_ConnectServer) error {
	md, ok := grpcmetadata.FromIncomingContext(stream.Context())
	if !ok || len(md.Get("authorization")) != 1 || md.Get("authorization")[0] != "Bearer "+h.token {
		h.done <- fmt.Errorf("plugin did not authenticate with the configured token")
		return nil
	}
	h.done <- h.runProtocol(stream)
	return nil
}

func (h *fakeProcessHost) runProtocol(stream wire.ProcessPlugin_ConnectServer) error {
	frame, err := stream.Recv()
	if err != nil || frame.GetHello() == nil || frame.GetHello().GetMetadata().GetName() != "orbit-kubernetes-go" {
		return fmt.Errorf("invalid plugin handshake: %v", err)
	}
	if err := stream.Send(&wire.CoreFrame{Payload: &wire.CoreFrame_Command{Command: &wire.PluginCommand{
		RequestId: 1, Kind: wire.PluginCommand_KIND_ACTIVATE, ConfigurationJson: h.configuration,
	}}}); err != nil {
		return err
	}
	if err := receiveCommandResult(stream, 1); err != nil {
		return err
	}
	request, err := anypb.New(&discoverywire.ResolveRequest{Service: "catalog"})
	if err != nil {
		return err
	}
	if err := stream.Send(&wire.CoreFrame{Payload: &wire.CoreFrame_CapabilityCall{CapabilityCall: &wire.CapabilityCall{
		RequestId: 2, Method: orbitdiscovery.ResolveMethod, Request: request,
	}}}); err != nil {
		return err
	}
	frame, err = stream.Recv()
	if err != nil || frame == nil {
		return fmt.Errorf("could not receive discovery response: %v", err)
	}
	result := frame.GetCapabilityResult()
	if result == nil || result.GetRequestId() != 2 || result.GetErrorCode() != "" || result.GetResponse() == nil {
		return fmt.Errorf("invalid discovery response: %v", err)
	}
	response := &discoverywire.ResolveResponse{}
	if err := result.GetResponse().UnmarshalTo(response); err != nil {
		return err
	}
	if len(response.GetInstances()) != 1 || response.GetInstances()[0].GetHost() != "10.0.0.2" || response.GetInstances()[0].GetPort() != 8080 {
		return fmt.Errorf("unexpected discovery result: %+v", response.GetInstances())
	}
	if err := stream.Send(&wire.CoreFrame{Payload: &wire.CoreFrame_Command{Command: &wire.PluginCommand{
		RequestId: 3, Kind: wire.PluginCommand_KIND_DEACTIVATE,
	}}}); err != nil {
		return err
	}
	if err := receiveCommandResult(stream, 3); err != nil {
		return err
	}
	return stream.Send(&wire.CoreFrame{Payload: &wire.CoreFrame_Shutdown{Shutdown: &wire.Shutdown{}}})
}

func receiveCommandResult(stream wire.ProcessPlugin_ConnectServer, requestID uint64) error {
	frame, err := stream.Recv()
	if err != nil || frame == nil {
		return fmt.Errorf("could not receive lifecycle response for request %d: %v", requestID, err)
	}
	result := frame.GetCommandResult()
	if result == nil || result.GetRequestId() != requestID || !result.GetSucceeded() {
		return fmt.Errorf("invalid lifecycle response for request %d: %v", requestID, err)
	}
	return nil
}

func ptr[T any](value T) *T { return &value }
