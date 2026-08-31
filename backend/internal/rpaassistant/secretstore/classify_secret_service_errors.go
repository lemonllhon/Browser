package secretstore

import "strings"

func classifyLinuxError(err error) State {
	message := strings.ToLower(err.Error())
	switch {
	case containsAny(message,
		"org.freedesktop.secret.error.islocked",
		"org.freedesktop.secret.error.nosession",
		"interactiveauthorizationrequired",
		"failed to unlock correct collection",
		"collection is locked"):
		return StateLocked
	case containsAny(message,
		"org.freedesktop.dbus.error.accessdenied",
		"org.freedesktop.secret.error.permissiondenied",
		"org.freedesktop.secret.error.notauthorized",
		"access denied",
		"permission denied",
		"not authorized"):
		return StateDenied
	case containsAny(message,
		"org.freedesktop.dbus.error.serviceunknown",
		"org.freedesktop.dbus.error.namehasnoowner",
		"org.freedesktop.dbus.error.noserver",
		"org.freedesktop.dbus.error.disconnected",
		"dbus_session_bus_address",
		"dbus-launch",
		"org.freedesktop.secrets was not provided",
		"connect: no such file or directory"):
		return StateUnavailable
	default:
		return StateUnavailable
	}
}
