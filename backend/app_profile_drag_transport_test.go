package backend

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestProfileDragCopiesBetweenTwoAppEndpoints(t *testing.T) {
	source, _ := newDraggedProfileTestApp(t, "A")
	target, group := newDraggedProfileTestApp(t, "B")
	profile, err := source.browserMgr.Create(BrowserProfileInput{ProfileName: "Portable fixture"})
	if err != nil {
		t.Fatal(err)
	}
	sourceData := source.browserMgr.ResolveUserDataDir(profile)
	const history = "independent fixture data"
	writeTestFile(t, filepath.Join(sourceData, "Default", "History"), history)

	sourcePort, err := source.profileDragEndpoint()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(source.profileDragTransport.close)
	t.Cleanup(target.profileDragTransport.close)
	key := strings.Repeat("b2", 32)
	if err := source.profileDragTransport.offer(profile.ProfileId, key); err != nil {
		t.Fatal(err)
	}
	token := profileDragTokenPrefix + strconv.Itoa(sourcePort) + ":" + key
	proxy, core := "proxy-B", "core-B"
	result, err := target.receiveDraggedProfile(context.Background(), token, ProfileDragTarget{
		GroupID: &group.GroupId, ProxyID: &proxy, CoreID: &core,
	})
	if err != nil {
		t.Fatal(err)
	}
	copy, err := target.browserMgr.ProfileDAO.GetById(result.ProfileID)
	if err != nil || copy == nil || copy.ProfileId == profile.ProfileId ||
		copy.GroupId != group.GroupId || copy.ProxyId != proxy || copy.CoreId != core {
		t.Fatalf("unexpected target profile: %+v, %v", copy, err)
	}
	copiedData := target.browserMgr.ResolveUserDataDir(copy)
	content, err := os.ReadFile(filepath.Join(copiedData, "Default", "History"))
	if err != nil || string(content) != history || copiedData == sourceData {
		t.Fatalf("target did not receive independent browser data: %q, %v", content, err)
	}
}

func TestProfileDragTransportAcceptsDelayedOneTimeOffer(t *testing.T) {
	var transport profileDragTransport
	port, err := transport.start(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		profileID := transport.consume(key)
		if profileID == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", profileDragContentType)
		_, _ = io.WriteString(w, profileID)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(transport.close)
	key := strings.Repeat("a1", 32)
	parsedPort, parsedKey, err := parseProfileDragToken(profileDragTokenPrefix + strconv.Itoa(port) + ":" + key)
	if err != nil || parsedPort != port || parsedKey != key {
		t.Fatalf("valid token did not parse: port %d, error %v", parsedPort, err)
	}
	if _, _, err := parseProfileDragToken(profileDragTokenPrefix + "127.0.0.1:" + key); err == nil {
		t.Fatal("token accepted an arbitrary host")
	}

	offered := make(chan error, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		offered <- transport.offer("source-profile", key)
	}()
	response, err := requestDraggedProfile(context.Background(), parsedPort, parsedKey)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || string(body) != "source-profile" {
		t.Fatalf("unexpected source profile %q, error %v", body, err)
	}
	if err := <-offered; err != nil {
		t.Fatal(err)
	}
	if transport.consume(key) != "" || transport.offer("other-profile", key) == nil {
		t.Fatal("spent token was reusable")
	}
}
