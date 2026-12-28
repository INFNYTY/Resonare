package leaf

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/INFNYTY/resonare/pkg/crypto"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

func TestBackupExportImportAndArchive(t *testing.T) {
	ctx := context.Background()
	key1, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc1, err := Open(ctx, Config{DataDir: t.TempDir(), MasterKey: key1})
	if err != nil {
		t.Fatalf("open svc1: %v", err)
	}
	defer svc1.Close()

	root1, _ := svc1.CreateRoot(ctx, "Alice Root")
	root1Pub, _ := hex.DecodeString(root1.RootPub)
	root2, _ := svc1.CreateRoot(ctx, "Second Root")
	root2Pub, _ := hex.DecodeString(root2.RootPub)

	lf, _ := svc1.CreateLeaf(ctx, root1Pub, "main", "Aria")
	leafPub, _ := hex.DecodeString(lf.LeafPub)
	_, leafPriv, _ := svc1.loadLeafPriv(ctx, leafPub)

	srvPub, _, _ := crypto.GenerateSigningKeypair()
	serverID := hex.EncodeToString(srvPub)
	_ = svc1.store.upsertServer(ctx, ServerRow{
		ServerID:   serverID,
		ServerPub:  srvPub,
		HostServer: "home.local",
		WSURL:      "ws://127.0.0.1:9999/ws",
		RootPub:    root1Pub,
		CreatedMs:  1000,
	})
	chID := [16]byte{0x11, 0x22}
	_ = svc1.store.upsertChannel(ctx, ChannelRow{
		ServerID:   serverID,
		ChannelID:  chID,
		HostServer: "home.local",
		Slug:       "general",
		Kind:       protocol.ChannelKindPublic,
		Title:      "General",
		LeafPub:    leafPub,
		LastSeq:    2,
	})

	msgObj, err := protocol.SealSigned(protocol.SignKindChannelMessage, leafPriv, protocol.ChannelMessagePayload{
		MessageID: [16]byte{1},
		ChannelID: chID,
		Text:      "hello backup",
		SentAtMs:  2000,
	})
	if err != nil {
		t.Fatalf("seal msg: %v", err)
	}
	if _, _, err := svc1.persistDelta(ctx, serverID, protocol.DeltaFrame{
		ChannelID:    chID,
		ChannelSeq:   1,
		ServerTimeMs: 2000,
		Object:       msgObj,
	}); err != nil {
		t.Fatalf("persist msg: %v", err)
	}

	cardObj, err := protocol.SealSigned(protocol.SignKindCardMessage, leafPriv, protocol.CardMessagePayload{
		MessageID:    [16]byte{2},
		ChannelID:    chID,
		CardType:     "bot.deploy_status.v1",
		Version:      1,
		Data:         map[string]any{"node": "linux-amd64", "nested": map[string]any{"ok": true}},
		FallbackText: "deploy ok",
		SentAtMs:     2100,
	})
	if err != nil {
		t.Fatalf("seal card: %v", err)
	}
	if _, _, err := svc1.persistDelta(ctx, serverID, protocol.DeltaFrame{
		ChannelID:    chID,
		ChannelSeq:   2,
		ServerTimeMs: 2100,
		Object:       cardObj,
	}); err != nil {
		t.Fatalf("persist card: %v", err)
	}

	if err := svc1.UpsertStylePack(ctx, StylePackView{
		PackID:       "preset.ops.cards",
		Enabled:      true,
		Priority:     50,
		ManifestJSON: `{"id":"preset.ops.cards","name":"Ops Cards"}`,
	}); err != nil {
		t.Fatalf("upsert style pack: %v", err)
	}
	if err := svc1.SetStyleSlotPref(ctx, "colors", "official.resonare.default"); err != nil {
		t.Fatalf("set slot pref: %v", err)
	}

	jsonArchive, err := svc1.ExportChannelArchiveJSON(ctx, serverID, chID)
	if err != nil {
		t.Fatalf("export json archive: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(jsonArchive, &parsed); err != nil {
		t.Fatalf("unmarshal json archive: %v", err)
	}
	mdArchive, err := svc1.ExportChannelArchiveMarkdown(ctx, serverID, chID)
	if err != nil || !strings.Contains(mdArchive, "hello backup") || !strings.Contains(mdArchive, "deploy ok") {
		t.Fatalf("unexpected md archive: %q (%v)", mdArchive, err)
	}

	backup, err := svc1.ExportEncryptedBackup(ctx, "strong-passphrase", nil)
	if err != nil {
		t.Fatalf("export backup: %v", err)
	}
	if !bytes.HasPrefix(backup, []byte(BackupMagic)) {
		t.Fatal("missing RSONEXP2 prefix")
	}

	key2, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc2, err := Open(ctx, Config{DataDir: t.TempDir(), MasterKey: key2})
	if err != nil {
		t.Fatalf("open svc2: %v", err)
	}
	defer svc2.Close()

	if _, err := svc2.ImportEncryptedBackup(ctx, backup, "wrong-pass"); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("expected ErrWrongPassphrase, got %v", err)
	}

	tampered := append([]byte(nil), backup...)
	tampered[len(BackupMagic)+4] ^= 0xff
	if _, err := svc2.ImportEncryptedBackup(ctx, tampered, "strong-passphrase"); err == nil {
		t.Fatal("expected tampered backup to fail")
	}

	sum, err := svc2.ImportEncryptedBackup(ctx, backup, "strong-passphrase")
	if err != nil {
		t.Fatalf("import backup: %v", err)
	}
	if sum.Roots != 2 || sum.Leaves != 1 || sum.Channels != 1 || sum.Messages != 2 || sum.StylePacks != 1 {
		t.Fatalf("unexpected import summary: %+v", sum)
	}
	restoredMsgs, err := svc2.ListMessages(ctx, serverID, chID)
	if err != nil || len(restoredMsgs) != 2 || restoredMsgs[0].Text != "hello backup" || restoredMsgs[1].Card == nil {
		t.Fatalf("unexpected restored messages: %+v (%v)", restoredMsgs, err)
	}
	packs, err := svc2.ListStylePacks(ctx)
	if err != nil || len(packs) != 1 || packs[0].PackID != "preset.ops.cards" {
		t.Fatalf("unexpected restored packs: %+v (%v)", packs, err)
	}
	slots, err := svc2.GetStyleSlotPrefs(ctx)
	if err != nil || slots["colors"] != "official.resonare.default" {
		t.Fatalf("unexpected restored slots: %+v (%v)", slots, err)
	}

	scoped, err := svc1.ExportEncryptedBackup(ctx, "scoped-pass", root2Pub)
	if err != nil {
		t.Fatalf("export scoped backup: %v", err)
	}
	key3, _ := crypto.RandomBytes(crypto.AEADKeySize)
	svc3, err := Open(ctx, Config{DataDir: t.TempDir(), MasterKey: key3})
	if err != nil {
		t.Fatalf("open svc3: %v", err)
	}
	defer svc3.Close()
	scopedSum, err := svc3.ImportEncryptedBackup(ctx, scoped, "scoped-pass")
	if err != nil || scopedSum.Roots != 1 || scopedSum.Leaves != 0 {
		t.Fatalf("unexpected scoped import summary: %+v (%v)", scopedSum, err)
	}
}