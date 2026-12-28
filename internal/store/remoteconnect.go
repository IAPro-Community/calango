package store

import "github.com/IAPro-Community/IAPro-SDK/remoteconnect"

// RemoteConnectSequences exposes the canonical SDK sequence store backed by
// this node's isolated SQLite database (migration 0025).
func (s *Store) RemoteConnectSequences() (*remoteconnect.SQLiteSequences, error) {
	return remoteconnect.NewSQLiteSequences(s.db)
}

// RemoteConnectDeviceGrants exposes the canonical SDK durable device grant
// store backed by this node's isolated SQLite database (migration 0025).
func (s *Store) RemoteConnectDeviceGrants() (*remoteconnect.SQLiteDeviceGrants, error) {
	return remoteconnect.NewSQLiteDeviceGrants(s.db)
}
