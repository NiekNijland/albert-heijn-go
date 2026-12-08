package albertheijn

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

const (
	// AnonymousProfile is the profile of public reads. It cannot be logged in.
	AnonymousProfile = "anonymous"

	maxProfileLength = 64
	directoryMode    = 0o700
	fileMode         = 0o600
)

// TokenStore persists the tokens of profiles. Implementations must be safe for concurrent use and
// should encrypt at rest when the medium needs it, see the docs. Errors returned by a store are
// reported as ReasonTokenStorage.
type TokenStore interface {
	// Get returns the tokens of a profile, and false when there are none.
	Get(ctx context.Context, profile string) (TokenSet, bool, error)
	// Put stores the tokens of a profile.
	Put(ctx context.Context, profile string, token TokenSet) error
	// Forget removes the tokens of a profile.
	Forget(ctx context.Context, profile string) error
}

// Locker is an optional interface of a TokenStore for cross-process locking. When the store
// implements it, token acquisition, refresh and logout hold the lock of the profile.
type Locker interface {
	// Lock blocks until the profile is locked and returns the function that unlocks it.
	Lock(ctx context.Context, profile string) (release func(), err error)
}

// ValidateProfile checks a profile name: 1 to 64 letters, digits, underscores or hyphens.
func ValidateProfile(profile string) error {
	if profile == "" || len(profile) > maxProfileLength {
		return invalidArgument(profileMessage)
	}

	for index := range len(profile) {
		char := profile[index]
		if !isProfileChar(char) {
			return invalidArgument(profileMessage)
		}
	}

	return nil
}

const profileMessage = "Profile names must contain 1–64 letters, digits, underscores or hyphens."

func isProfileChar(char byte) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '_' || char == '-'
}

// MemoryStore is a TokenStore in process memory. It is the default.
type MemoryStore struct {
	mu     sync.Mutex
	tokens map[string]TokenSet
}

// NewMemoryStore creates an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{tokens: map[string]TokenSet{}}
}

// Get returns the tokens of a profile.
func (s *MemoryStore) Get(_ context.Context, profile string) (TokenSet, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	token, ok := s.tokens[profile]

	return token, ok, nil
}

// Put stores the tokens of a profile.
func (s *MemoryStore) Put(_ context.Context, profile string, token TokenSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.tokens[profile] = token

	return nil
}

// Forget removes the tokens of a profile.
func (s *MemoryStore) Forget(_ context.Context, profile string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.tokens, profile)

	return nil
}

// FileStore keeps one JSON file per profile in a directory. The directory is created with mode 0700,
// files are written with mode 0600 through a temporary file and a rename, and the file name is the
// SHA-256 of "clientID:profile". The tokens are stored in plain text: encrypt at rest by wrapping
// the store, see the docs.
type FileStore struct {
	dir      string
	clientID string
}

// NewFileStore creates the directory when needed. Pass the client id of the Config so that
// profiles of different clients do not share files; an empty client id means DefaultClientID.
func NewFileStore(dir, clientID string) (*FileStore, error) {
	if dir == "" {
		return nil, configurationError("The token directory must not be empty.")
	}

	if clientID == "" {
		clientID = DefaultClientID
	}

	if err := os.MkdirAll(dir, directoryMode); err != nil {
		return nil, &Error{
			Reason:  ReasonTokenStorage,
			Message: "AH credentials cannot be stored. Check the token directory permissions.",
			Cause:   err,
		}
	}

	return &FileStore{dir: dir, clientID: clientID}, nil
}

func (s *FileStore) path(profile string) (string, error) {
	if err := ValidateProfile(profile); err != nil {
		return "", err
	}

	sum := sha256.Sum256([]byte(s.clientID + ":" + profile))

	return filepath.Join(s.dir, hex.EncodeToString(sum[:])+".json"), nil
}

type fileToken struct {
	AccessToken   string  `json:"access_token"`
	RefreshToken  *string `json:"refresh_token"`
	ExpiresAt     int64   `json:"expires_at"`
	Authenticated bool    `json:"authenticated"`
}

// Get reads the tokens of a profile.
func (s *FileStore) Get(ctx context.Context, profile string) (TokenSet, bool, error) {
	path, err := s.path(profile)
	if err != nil {
		return TokenSet{}, false, err
	}

	if err := ctx.Err(); err != nil {
		return TokenSet{}, false, fmt.Errorf("reading token file: %w", err)
	}

	content, err := os.ReadFile(path) //nolint:gosec // the path is a hash inside the configured directory
	if errors.Is(err, fs.ErrNotExist) {
		return TokenSet{}, false, nil
	}

	if err != nil {
		return TokenSet{}, false, storageError("Stored AH credentials cannot be read. Reconnect this profile.", err)
	}

	data, err := decodeJSON(string(content), maxJSONDepth)
	if err != nil {
		return TokenSet{}, false, storageError("Stored AH credentials cannot be read. Reconnect this profile.", err)
	}

	token, err := tokenFromFile(data)
	if err != nil {
		return TokenSet{}, false, storageError("Stored AH credentials cannot be read. Reconnect this profile.", err)
	}

	return token, true, nil
}

func tokenFromFile(data any) (TokenSet, error) {
	object, err := asObject(data, false)
	if err != nil {
		return TokenSet{}, err
	}

	access, err := requiredString(valueOf(object, "access_token"))
	if err != nil {
		return TokenSet{}, err
	}

	refresh, err := stringOr(valueOf(object, "refresh_token"), "")
	if err != nil {
		return TokenSet{}, err
	}

	expires, ok := valueOf(object, "expires_at").(int64)
	if !ok {
		return TokenSet{}, malformed(false)
	}

	authenticated, ok := valueOf(object, "authenticated").(bool)
	if !ok {
		return TokenSet{}, malformed(false)
	}

	return TokenSet{AccessToken: access, RefreshToken: refresh, ExpiresAt: expires, Authenticated: authenticated}, nil
}

// Put writes the tokens of a profile atomically.
func (s *FileStore) Put(ctx context.Context, profile string, token TokenSet) error {
	path, err := s.path(profile)
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("writing token file: %w", err)
	}

	record := fileToken{AccessToken: token.AccessToken, ExpiresAt: token.ExpiresAt, Authenticated: token.Authenticated}
	if token.RefreshToken != "" {
		record.RefreshToken = &token.RefreshToken
	}

	content, err := marshalPlain(record)
	if err != nil {
		return storageError("AH credentials cannot be stored. Check the token directory permissions.", err)
	}

	if err := writeAtomic(s.dir, path, content); err != nil {
		return storageError("AH credentials cannot be stored. Check the token directory permissions.", err)
	}

	return nil
}

func writeAtomic(dir, path string, content []byte) error {
	temp, err := os.CreateTemp(dir, ".token-*")
	if err != nil {
		return fmt.Errorf("creating temporary file: %w", err)
	}

	cleanup := func(cause error) error {
		_ = temp.Close()
		_ = os.Remove(temp.Name())

		return cause
	}

	if err := temp.Chmod(fileMode); err != nil {
		return cleanup(fmt.Errorf("setting file mode: %w", err))
	}

	if _, err := temp.Write(content); err != nil {
		return cleanup(fmt.Errorf("writing file: %w", err))
	}

	if err := temp.Sync(); err != nil {
		return cleanup(fmt.Errorf("syncing file: %w", err))
	}

	if err := temp.Close(); err != nil {
		return cleanup(fmt.Errorf("closing file: %w", err))
	}

	if err := os.Rename(temp.Name(), path); err != nil {
		return cleanup(fmt.Errorf("renaming file: %w", err))
	}

	return nil
}

// Forget removes the tokens of a profile.
func (s *FileStore) Forget(ctx context.Context, profile string) error {
	path, err := s.path(profile)
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("removing token file: %w", err)
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return storageError("AH credentials cannot be removed. Check the token directory permissions.", err)
	}

	return nil
}

func storageError(message string, cause error) *Error {
	return &Error{Reason: ReasonTokenStorage, Message: message, Cause: cause}
}
