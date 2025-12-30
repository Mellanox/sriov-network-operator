// Copyright 2025 sriov-network-device-plugin authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package bridge

import (
	"context"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/log"

	sriovnetworkv1 "github.com/k8snetworkplumbingwg/sriov-network-operator/api/v1"
	constants "github.com/k8snetworkplumbingwg/sriov-network-operator/pkg/consts"
	"github.com/k8snetworkplumbingwg/sriov-network-operator/pkg/host/internal/bridge/ovs"
	ovsStorePkg "github.com/k8snetworkplumbingwg/sriov-network-operator/pkg/host/internal/bridge/ovs/store"
	"github.com/k8snetworkplumbingwg/sriov-network-operator/pkg/host/types"
)

type bridge struct {
	ovs ovs.Interface
}

// New return default implementation of the BridgeInterface
func New() types.BridgeInterface {
	return &bridge{
		ovs: ovs.New(ovsStorePkg.New()),
	}
}

// DiscoverBridges returns information about managed bridges on the host
func (b *bridge) DiscoverBridges() (sriovnetworkv1.Bridges, error) {
	log.Log.V(2).Info("DiscoverBridges(): discover managed bridges")
	discoveredOVSBridges, err := b.ovs.GetOVSBridges(context.Background())
	if err != nil {
		log.Log.Error(err, "DiscoverBridges(): failed to discover managed OVS bridges")
		return sriovnetworkv1.Bridges{}, err
	}
	return sriovnetworkv1.Bridges{OVS: discoveredOVSBridges}, nil
}

// ConfigureBridge configure managed bridges for the host
func (b *bridge) ConfigureBridges(bridgesSpec sriovnetworkv1.Bridges, bridgesStatus sriovnetworkv1.Bridges) error {
	log.Log.V(1).Info("ConfigureBridges(): configure bridges")
	if len(bridgesSpec.OVS) == 0 && len(bridgesStatus.OVS) == 0 {
		// there are no reported OVS bridges in the status and the spec doesn't contains bridges.
		// no need to validated configuration
		log.Log.V(2).Info("ConfigureBridges(): configuration is not required")
		return nil
	}
	for _, curBr := range bridgesStatus.OVS {
		found := false
		for _, desiredBr := range bridgesSpec.OVS {
			if curBr.Name == desiredBr.Name {
				found = true
				break
			}
		}
		if !found {
			if err := b.ovs.RemoveOVSBridge(context.Background(), curBr.Name); err != nil {
				log.Log.Error(err, "ConfigureBridges(): failed to remove OVS bridge", "bridge", curBr.Name)
				return err
			}
		}
	}
	// create bridges, existing bridges will be updated only if the new config doesn't match current config
	for i := range bridgesSpec.OVS {
		desiredBr := bridgesSpec.OVS[i]
		if err := b.ovs.CreateOVSBridge(context.Background(), &desiredBr); err != nil {
			log.Log.Error(err, "ConfigureBridges(): failed to create OVS bridge", "bridge", desiredBr.Name)
			return err
		}
	}
	return nil
}

// ConfigureBridgesGrouping configure bridges grouping for the host
func (b *bridge) ConfigureBridgesGrouping(interfaces sriovnetworkv1.Interfaces, name, groupingPolicy string) error {
	if groupingPolicy != "" {
		if groupingPolicy != constants.OvsGroupingPolicyAll {
			log.Log.V(2).Info("DiscoverBridges(): Not supported bridge group policy, skipping", "GroupingPolicy", groupingPolicy)
			return nil
		}
		if len(interfaces) == 0 {
			return fmt.Errorf("unsupported configuration, interfaces list must contain at least one element")
		}

		uplink := &sriovnetworkv1.OVSUplinkConfigExt{
			PciAddress: interfaces[0].PciAddress,
			Name:       interfaces[0].Name,
		}
		brName := name + "-all"
		bridgeConf := &sriovnetworkv1.OVSConfigExt{
			Name:    brName,
			Uplinks: []sriovnetworkv1.OVSUplinkConfigExt{*uplink},
		}
		err := b.ovs.CreateOVSBridge(context.Background(), bridgeConf)
		if err != nil {
			log.Log.Error(err, "ConfigureBridgesGrouping(): failed to create OVS bridge", "name", bridgeConf.Name)
			return err
		}

		for _, iface := range interfaces[1:] {
			err := b.ovs.AddInterfaceToOVSBridge(context.Background(), brName, iface.Name)
			if err != nil {
				log.Log.Error(err, "ConfigureBridgesGrouping(): failed to add interface to OVS bridge", "name", bridgeConf.Name, "iface", iface.Name)
				return err
			}
		}
	}

	return nil
}

// DetachUplinkAndVFRepresentorsFromManagedBridge detaches a PF uplink and all of
// its VF representors from a managed bridge.
func (b *bridge) DetachUplinkAndVFRepresentorsFromManagedBridge(pciAddr string) error {
	log.Log.V(1).Info("DetachUplinkAndVFRepresentorsFromManagedBridge(): detach uplink and VF representors", "pciAddr", pciAddr)
	if err := b.ovs.DetachUplinkAndVFRepresentorsFromOVSBridge(context.Background(), pciAddr); err != nil {
		log.Log.Error(err, "DetachUplinkAndVFRepresentorsFromManagedBridge(): failed to detach uplink and VF representors from OVS bridge", "pciAddr", pciAddr)
		return fmt.Errorf("failed to detach uplink and VF representors for device %s: %w", pciAddr, err)
	}
	return nil
}
