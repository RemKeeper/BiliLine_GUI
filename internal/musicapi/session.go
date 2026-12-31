package musicapi

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type cookie struct {
	Name, Value string
	Expires     time.Time
}

func (v cookie) valid() bool {
	if v.Name != "MUSIC_U" && v.Name != "__csrf" || v.Value == "" {
		return false
	}
	if !v.Expires.IsZero() && !time.Now().Before(v.Expires) {
		return false
	}
	return (&http.Cookie{Name: v.Name, Value: v.Value}).Valid() == nil
}

func (c *Client) value(name string) string {
	for _, v := range c.session {
		if v.Name == name && v.valid() {
			return v.Value
		}
	}
	return ""
}

func (c *Client) load() error {
	b, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	raw, err := ProtectSession(b, false)
	if err != nil || json.Unmarshal(raw, &c.session) != nil || c.value("MUSIC_U") == "" {
		return c.Logout()
	}
	return nil
}

func (c *Client) save(cookies []*http.Cookie) error {
	var next []cookie
	loggedIn := false
	for _, v := range cookies {
		item := cookie{v.Name, v.Value, v.Expires}
		if v.MaxAge > 0 {
			item.Expires = time.Now().Add(time.Duration(v.MaxAge) * time.Second)
		}
		if v.MaxAge < 0 || !item.valid() {
			continue
		}
		next = append(next, item)
		loggedIn = loggedIn || item.Name == "MUSIC_U"
	}
	if !loggedIn {
		return errors.New("未收到有效的网易云音乐登录凭据")
	}
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	b, err = ProtectSession(b, true)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(c.path), 0700); err != nil {
		return err
	}
	stage := c.path + "." + rand.Text()
	f, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(stage)
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(stage, c.path); err != nil {
		return err
	}
	c.session = next
	return nil
}
