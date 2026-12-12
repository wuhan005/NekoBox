package conf

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSampleConfiguration(t *testing.T) {
	file := File
	app, security, server, database, redis := App, Security, Server, Database, Redis
	captcha, recaptcha, goCaptcha := Captcha, Recaptcha, GoCaptcha
	upload, mail, creem, service := Upload, Mail, Creem, Service
	t.Cleanup(func() {
		File = file
		App, Security, Server, Database, Redis = app, security, server, database, redis
		Captcha, Recaptcha, GoCaptcha = captcha, recaptcha, goCaptcha
		Upload, Mail, Creem, Service = upload, mail, creem, service
	})

	sample, err := os.ReadFile("../../conf/app.sample.ini")
	require.NoError(t, err)
	sample = bytes.Replace(sample, []byte(`external_url = ""`), []byte(`external_url = "https://box.example.test/"`), 1)
	sample = bytes.Replace(sample, []byte(`salt = ""`), []byte(`salt = "a # b;c"`), 1)
	path := filepath.Join(t.TempDir(), "app.ini")
	require.NoError(t, os.WriteFile(path, sample, 0600))
	t.Setenv("NEKOBOX_CONFIG_PATH", path)
	require.NoError(t, Init())
	require.Equal(t, "https://box.example.test", App.ExternalURL)
	require.Equal(t, 80, Server.Port)
	require.Equal(t, "a # b;c", Server.Salt)
	require.Equal(t, 5*time.Second, Server.DrainDelay)
	require.Equal(t, 30*time.Second, Server.ShutdownTimeout)
	require.Equal(t, "mysql", Database.Type)
	require.Equal(t, "127.0.0.1", Database.Host)
	require.EqualValues(t, 3306, Database.Port)
	require.Equal(t, "127.0.0.1:6379", Redis.Addr)
}
