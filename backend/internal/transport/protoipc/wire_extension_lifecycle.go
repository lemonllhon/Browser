package protoipc

import "google.golang.org/protobuf/encoding/protowire"

type ExtensionLifecycleRequest struct {
	Action, ExtensionID, GroupID, ProfileID, PlanID, SnapshotID string
	GroupIDs, ProfileIDs                                        []string
	Sync                                                        bool
	Decisions                                                   map[string]string
}

func DecodeExtensionLifecycleRequest(payload []byte) (ExtensionLifecycleRequest, error) {
	result := ExtensionLifecycleRequest{Decisions: map[string]string{}}
	err := consumeFields(payload, func(field protowire.Number, typ protowire.Type, value []byte) error {
		if field == 9 {
			x, err := consumeBoolValue(typ, value)
			result.Sync = x
			return err
		}
		if field == 10 {
			data, err := consumeBytesValue(typ, value)
			if err != nil {
				return err
			}
			var id, decision string
			err = consumeFields(data, func(n protowire.Number, t protowire.Type, v []byte) error {
				if n != 1 && n != 2 {
					return nil
				}
				x, e := consumeStringValue(t, v)
				if n == 1 {
					id = x
				} else {
					decision = x
				}
				return e
			})
			if err == nil {
				result.Decisions[id] = decision
			}
			return err
		}
		if field < 1 || field > 8 {
			return nil
		}
		text, err := consumeStringValue(typ, value)
		if err != nil {
			return err
		}
		switch field {
		case 1:
			result.Action = text
		case 2:
			result.ExtensionID = text
		case 3:
			result.GroupID = text
		case 4:
			result.ProfileID = text
		case 5:
			result.PlanID = text
		case 6:
			result.SnapshotID = text
		case 7:
			result.GroupIDs = append(result.GroupIDs, text)
		case 8:
			result.ProfileIDs = append(result.ProfileIDs, text)
		}
		return nil
	})
	return result, err
}
