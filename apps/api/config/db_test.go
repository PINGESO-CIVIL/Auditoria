package config

import "testing"

func TestConnectDB(t *testing.T) {
	ConnectDB()

	if DB == nil {
		t.Fatal("DB no debería ser nil después de ConnectDB()")
	}
	t.Cleanup(func() { _ = DB.Close() })
}
