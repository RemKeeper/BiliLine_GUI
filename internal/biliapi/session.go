package biliapi

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"BiliLine_Windows/internal/musicapi"
)

func (c *Client) QR() (string, string, error) {
	c.pending = ""
	c.loginJar, _ = cookiejar.New(nil)
	login := *c.http
	login.Jar = c.loginJar
	var result struct {
		Key string `json:"qrcode_key"`
		URL string
	}
	if _, err := request(&login, passport+"generate", "", &result); err != nil {
		return "", "", err
	}
	u, err := url.Parse(result.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(u.Hostname(), ".bilibili.com") || result.Key == "" {
		return "", "", invalidResponse
	}
	c.pending = result.Key
	return result.Key, result.URL, nil
}

func (c *Client) CheckQR(key string) (int, error) {
	if key == "" || key != c.pending {
		return 800, nil
	}
	login := *c.http
	login.Jar = c.loginJar
	var result struct{ Code *int }
	cookies, err := request(&login, passport+"poll", url.Values{"qrcode_key": {key}}.Encode(), &result)
	if err != nil {
		return 0, err
	}
	if result.Code == nil {
		return 0, invalidResponse
	}
	switch *result.Code {
	case 86101:
		return 801, nil
	case 86090:
		return 802, nil
	case 86038:
		c.pending, c.loginJar = "", nil
		return 800, nil
	case 0:
		c.pending, c.loginJar = "", nil
		if err := c.save(cookies); err != nil {
			return 0, err
		}
		return 803, nil
	default:
		return 0, fmt.Errorf("哔哩哔哩扫码登录失败（%d）", *result.Code)
	}
}

type sessionCookie struct {
	Name, Value string
	Expires     time.Time
}

func sessionName(name string) bool {
	switch name {
	case "SESSDATA", "bili_jct", "DedeUserID", "DedeUserID__ckMd5", "sid":
		return true
	}
	return false
}

func sessionJar(values []sessionCookie) (http.CookieJar, error) {
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(api + "/")
	for _, item := range values {
		if !sessionName(item.Name) {
			continue
		}
		cookie := &http.Cookie{Name: item.Name, Value: item.Value, Expires: item.Expires, Secure: true, Path: "/"}
		if cookie.Valid() == nil && cookie.Value != "" {
			jar.SetCookies(u, []*http.Cookie{cookie})
		}
	}
	for _, cookie := range jar.Cookies(u) {
		if cookie.Name == "SESSDATA" {
			return jar, nil
		}
	}
	return nil, errors.New("未收到有效的哔哩哔哩登录凭据")
}

func (c *Client) load() error {
	b, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var values []sessionCookie
	raw, err := musicapi.ProtectSession(b, false)
	if err != nil || json.Unmarshal(raw, &values) != nil {
		return c.Logout()
	}
	jar, err := sessionJar(values)
	if err != nil {
		return c.Logout()
	}
	c.http.Jar = jar
	return nil
}

func (c *Client) save(cookies []*http.Cookie) error {
	var values []sessionCookie
	for _, cookie := range cookies {
		if cookie.MaxAge < 0 || !sessionName(cookie.Name) {
			continue
		}
		expires := cookie.Expires
		if cookie.MaxAge > 0 {
			expires = time.Now().Add(time.Duration(cookie.MaxAge) * time.Second)
		}
		values = append(values, sessionCookie{cookie.Name, cookie.Value, expires})
	}
	jar, err := sessionJar(values)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	b, err := musicapi.ProtectSession(raw, true)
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
	c.http.Jar = jar
	c.keyExpires = time.Time{}
	return nil
}

func (c *Client) Logout() error {
	c.pending, c.loginJar = "", nil
	c.http.Jar, _ = cookiejar.New(nil)
	c.keyExpires = time.Time{}
	err := os.Remove(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
