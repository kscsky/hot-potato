package httpapi

import (
	"net/http"
	"testing"
)

func TestDevicesAndPushTokens(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("device@example.com")
	workspace := client.createWorkspace("Device Lab", "device-lab")

	var devices deviceSessionsResponse
	client.do("GET", "/api/me/devices", nil, "", nil, http.StatusOK, &devices)
	if len(devices.Devices) == 0 {
		t.Fatal("expected the current session")
	}
	current := 0
	for _, device := range devices.Devices {
		if device.Current {
			current++
		}
	}
	if current != 1 {
		t.Fatalf("current devices = %+v", devices.Devices)
	}

	var pushToken pushTokenDTO
	client.do("POST", "/api/me/push-tokens", map[string]any{
		"provider": "expo", "token": "ExponentPushToken[test]",
		"platform": "ios", "app_version": "1.0.0", "workspace_id": workspace.ID,
	}, client.csrf, nil, http.StatusCreated, &pushToken)
	if pushToken.ID == "" || pushToken.Provider != "expo" {
		t.Fatalf("push token = %+v", pushToken)
	}
	client.do("DELETE", "/api/me/push-tokens/"+pushToken.ID,
		nil, client.csrf, nil, http.StatusOK, nil)
	client.do("DELETE", "/api/me/push-tokens/"+pushToken.ID,
		nil, client.csrf, nil, http.StatusNotFound, nil)
}
