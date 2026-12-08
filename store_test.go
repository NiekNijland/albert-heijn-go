package albertheijn_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

func TestValidateProfile(t *testing.T) {
	t.Parallel()

	for _, profile := range []string{"a", "personal", "A_b-9", strings.Repeat("a", 64), albertheijn.AnonymousProfile} {
		mustNoError(t, albertheijn.ValidateProfile(profile))
	}

	for _, profile := range []string{"", "a b", "a/b", "é", "a.b", strings.Repeat("a", 65), "a\n"} {
		apiErr := expectReason(t, albertheijn.ValidateProfile(profile), albertheijn.ReasonInvalidArgument)
		equal(t, apiErr.Message, "Profile names must contain 1–64 letters, digits, underscores or hyphens.")
	}
}

func TestStoresRoundTripTokens(t *testing.T) {
	t.Parallel()

	file, err := albertheijn.NewFileStore(filepath.Join(t.TempDir(), "tokens"), "")
	mustNoError(t, err)

	for name, store := range map[string]albertheijn.TokenStore{"memory": albertheijn.NewMemoryStore(), "file": file} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := background()

			_, found, err := store.Get(ctx, "personal")
			mustNoError(t, err)
			equal(t, found, false)

			token := albertheijn.TokenSet{AccessToken: "a", RefreshToken: "r", ExpiresAt: 99, Authenticated: true}
			mustNoError(t, store.Put(ctx, "personal", token))

			stored, found, err := store.Get(ctx, "personal")
			mustNoError(t, err)
			equal(t, found, true)
			equal(t, stored, token)

			anonymous := albertheijn.TokenSet{AccessToken: "anon", ExpiresAt: 5}
			mustNoError(t, store.Put(ctx, "other", anonymous))

			stored, _, _ = store.Get(ctx, "other")
			equal(t, stored, anonymous)

			mustNoError(t, store.Forget(ctx, "personal"))
			mustNoError(t, store.Forget(ctx, "personal"))

			_, found, _ = store.Get(ctx, "personal")
			equal(t, found, false)

			_, found, _ = store.Get(ctx, "other")
			equal(t, found, true)

			if name != "file" {
				return
			}

			for _, call := range []func() error{
				func() error { _, _, err := store.Get(ctx, "a b"); return err },
				func() error { return store.Put(ctx, "a b", token) },
				func() error { return store.Forget(ctx, "a b") },
			} {
				expectReason(t, call(), albertheijn.ReasonInvalidArgument)
			}
		})
	}
}

func TestFileStoreUsesPrivatePermissionsAndHashedNames(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}

	dir := filepath.Join(t.TempDir(), "nested", "tokens")
	store, err := albertheijn.NewFileStore(dir, "appie-ios")
	mustNoError(t, err)

	info, err := os.Stat(dir)
	mustNoError(t, err)
	equal(t, info.Mode().Perm(), os.FileMode(0o700))

	mustNoError(t, store.Put(background(), "personal", albertheijn.TokenSet{AccessToken: "secret-access", RefreshToken: "secret-refresh", ExpiresAt: 1}))

	entries, err := os.ReadDir(dir)
	mustNoError(t, err)
	equal(t, len(entries), 1)

	name := entries[0].Name()
	equal(t, strings.Contains(name, "personal"), false)
	equal(t, strings.HasSuffix(name, ".json"), true)

	file, err := entries[0].Info()
	mustNoError(t, err)
	equal(t, file.Mode().Perm(), os.FileMode(0o600))

	content, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // path inside the test directory
	mustNoError(t, err)
	contains(t, string(content), `"access_token":"secret-access"`)
	contains(t, string(content), `"refresh_token":"secret-refresh"`)

	// A second client id uses another file for the same profile.
	other, err := albertheijn.NewFileStore(dir, "other-client")
	mustNoError(t, err)
	mustNoError(t, other.Put(background(), "personal", albertheijn.TokenSet{AccessToken: "x"}))

	entries, _ = os.ReadDir(dir)
	equal(t, len(entries), 2)
}

func TestFileStoreCorruptAndUnreadableFilesAreTokenStorageErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := albertheijn.NewFileStore(dir, "")
	mustNoError(t, err)
	mustNoError(t, store.Put(background(), "personal", albertheijn.TokenSet{AccessToken: "a", ExpiresAt: 1}))

	entries, _ := os.ReadDir(dir)
	path := filepath.Join(dir, entries[0].Name())

	for name, content := range map[string]string{
		"not json":     "{",
		"not object":   "[1]",
		"no access":    `{"expires_at":1,"authenticated":true}`,
		"expiry type":  `{"access_token":"a","expires_at":"1","authenticated":true}`,
		"auth type":    `{"access_token":"a","expires_at":1,"authenticated":"yes"}`,
		"refresh type": `{"access_token":"a","refresh_token":5,"expires_at":1,"authenticated":true}`,
		"empty":        ``,
	} {
		mustNoError(t, os.WriteFile(path, []byte(content), 0o600))

		_, _, err := store.Get(background(), "personal")

		apiErr := expectReason(t, err, albertheijn.ReasonTokenStorage)
		equal(t, apiErr.Message, "Stored AH credentials cannot be read. Reconnect this profile.")

		if name == "not json" {
			equal(t, strings.Contains(apiErr.Error(), "{"), false)
		}
	}

	// A directory in place of the file cannot be read either.
	mustNoError(t, os.Remove(path))
	mustNoError(t, os.Mkdir(path, 0o700))
	mustNoError(t, os.WriteFile(filepath.Join(path, "inner"), nil, 0o600))

	_, _, err = store.Get(background(), "personal")
	expectReason(t, err, albertheijn.ReasonTokenStorage)

	err = store.Forget(background(), "personal")
	expectReason(t, err, albertheijn.ReasonTokenStorage)
}

func TestFileStoreWriteFailuresAndConstruction(t *testing.T) {
	t.Parallel()

	_, err := albertheijn.NewFileStore("", "")
	expectReason(t, err, albertheijn.ReasonConfiguration)

	blocker := filepath.Join(t.TempDir(), "file")
	mustNoError(t, os.WriteFile(blocker, nil, 0o600))

	_, err = albertheijn.NewFileStore(filepath.Join(blocker, "sub"), "")
	apiErr := expectReason(t, err, albertheijn.ReasonTokenStorage)
	equal(t, apiErr.Message, "AH credentials cannot be stored. Check the token directory permissions.")

	dir := t.TempDir()
	store, err := albertheijn.NewFileStore(dir, "")
	mustNoError(t, err)
	mustNoError(t, os.RemoveAll(dir))

	err = store.Put(background(), "personal", albertheijn.TokenSet{AccessToken: "a"})
	expectReason(t, err, albertheijn.ReasonTokenStorage)
}

func TestStoresStopOnCancelledContexts(t *testing.T) {
	t.Parallel()

	store, err := albertheijn.NewFileStore(t.TempDir(), "")
	mustNoError(t, err)

	ctx, cancel := contextWithCancel()
	cancel()

	_, _, err = store.Get(ctx, "personal")
	equal(t, err != nil, true)

	equal(t, store.Put(ctx, "personal", albertheijn.TokenSet{}) != nil, true)
	equal(t, store.Forget(ctx, "personal") != nil, true)
}
