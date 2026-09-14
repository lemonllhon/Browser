package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"google.golang.org/protobuf/encoding/protowire"
	"trace-browser/backend/internal/transport/protoipc"
)

func extensionProtoString(out []byte, n protowire.Number, value string) []byte {
	if value == "" {
		return out
	}
	return protowire.AppendString(protowire.AppendTag(out, n, protowire.BytesType), value)
}
func extensionProtoBytes(out []byte, n protowire.Number, value []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(out, n, protowire.BytesType), value)
}
func extensionProtoBool(out []byte, n protowire.Number, value bool) []byte {
	if !value {
		return out
	}
	return protowire.AppendVarint(protowire.AppendTag(out, n, protowire.VarintType), 1)
}

func encodeExtensionInitPlan(plan ExtensionInitPlan) []byte {
	var out []byte
	for i, s := range []string{plan.ID, plan.GroupID, plan.ProfileID, plan.CreatedAt, plan.Status} {
		out = extensionProtoString(out, protowire.Number(i+1), s)
	}
	for _, item := range plan.Items {
		var raw []byte
		for i, s := range []string{item.ExtensionID, item.Name, item.Version, item.ChromeID, item.SnapshotID, item.SourceProfileID, item.SourceProfileName, item.ClosedAt, item.Status, item.CurrentGroupID, item.RestoreSnapshotID, item.Decision} {
			raw = extensionProtoString(raw, protowire.Number(i+1), s)
		}
		raw = extensionProtoBool(raw, 13, item.HasData)
		raw = extensionProtoBool(raw, 14, item.SourceConflict)
		raw = extensionProtoString(raw, 15, item.CurrentGroupName)
		out = extensionProtoBytes(out, 6, raw)
	}
	out = extensionProtoString(out, 7, plan.GroupName)
	out = extensionProtoString(out, 8, plan.ProfileName)
	return out
}

func encodeExtensionSnapshotInfo(snapshot ExtensionSnapshot) []byte {
	var out []byte
	for i, s := range []string{snapshot.ID, snapshot.GroupID, snapshot.ExtensionID, snapshot.ChromeID, snapshot.Name, snapshot.Version, snapshot.ProfileID, snapshot.ProfileName, snapshot.ClosedAt, snapshot.ParentID} {
		out = extensionProtoString(out, protowire.Number(i+1), s)
	}
	out = extensionProtoBool(out, 11, snapshot.HasData)
	return out
}

func (a *App) handleProtoExtensionLifecycle(ctx context.Context, request protoipc.Envelope) ([]byte, *protoipc.RPCError) {
	if rpcErr := a.ensureProtoBrowserReady(ctx); rpcErr != nil {
		return nil, rpcErr
	}
	input, err := protoipc.DecodeExtensionLifecycleRequest(request.Payload)
	if err != nil {
		return nil, protoBrowserOperationError("插件请求解码失败", err)
	}
	var out []byte
	switch input.Action {
	case "groups":
		var ids []string
		ids, err = a.BrowserExtensionGroups(input.ExtensionID)
		for _, id := range ids {
			out = extensionProtoString(out, 1, id)
		}
	case "set-groups":
		err = a.BrowserExtensionSetGroups(input.ExtensionID, input.GroupIDs)
	case "prepare":
		var plan ExtensionInitPlan
		plan, err = a.BrowserExtensionPrepareGroupPlan(input.GroupID)
		if err == nil {
			out = extensionProtoBytes(out, 2, encodeExtensionInitPlan(plan))
		}
	case "pending":
		var plan ExtensionInitPlan
		plan, err = a.BrowserExtensionPendingPlan(input.ProfileID)
		if err == nil {
			out = extensionProtoBytes(out, 2, encodeExtensionInitPlan(plan))
		}
	case "resolve":
		err = a.BrowserExtensionResolvePlan(input.PlanID, input.Decisions)
	case "apply":
		err = a.BrowserExtensionApplyPending(input.ProfileID)
	case "schedule":
		err = a.BrowserExtensionScheduleProfiles(input.ProfileIDs, input.GroupID, input.Sync)
	case "capture":
		err = a.BrowserExtensionCaptureGroupSource(input.ProfileID, input.ExtensionID, input.GroupID)
	case "collect":
		var ids []string
		ids, err = a.BrowserExtensionCollectProfile(input.ProfileID, input.GroupID)
		for _, id := range ids {
			out = extensionProtoString(out, 1, id)
		}
	case "select":
		err = a.BrowserExtensionSelectGroupSnapshot(input.GroupID, input.ExtensionID, input.SnapshotID)
	case "versions":
		var group ExtensionGroupState
		group, _, err = readExtensionRecord[ExtensionGroupState](a, "group", input.GroupID)
		if err == nil {
			out = extensionProtoString(out, 4, group.Heads[input.ExtensionID])
			for _, id := range group.Conflicts[input.ExtensionID] {
				out = extensionProtoString(out, 6, id)
			}
			store, e := a.extensionLifecycleStore()
			if e != nil {
				err = e
				break
			}
			records, e := store.List("snapshot")
			if e != nil {
				err = e
				break
			}
			snapshots := []ExtensionSnapshot{}
			for _, raw := range records {
				var snapshot ExtensionSnapshot
				if e = json.Unmarshal(raw, &snapshot); e != nil {
					err = e
					break
				}
				if snapshot.GroupID == input.GroupID && snapshot.ExtensionID == input.ExtensionID && snapshot.ClosedAt != "" {
					snapshots = append(snapshots, snapshot)
				}
			}
			sort.Slice(snapshots, func(i, j int) bool { return snapshots[i].ClosedAt > snapshots[j].ClosedAt })
			if len(snapshots) > 100 {
				snapshots = snapshots[:100]
			}
			for _, snapshot := range snapshots {
				out = extensionProtoBytes(out, 3, encodeExtensionSnapshotInfo(snapshot))
			}
		}
	default:
		err = fmt.Errorf("未知插件操作：%s", input.Action)
	}
	if err != nil {
		return nil, protoBrowserOperationError("插件操作失败", err)
	}
	return out, nil
}
