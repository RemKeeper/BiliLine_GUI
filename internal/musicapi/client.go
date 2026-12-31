// Package musicapi accesses NetEase directly, without a proxy or alternative music sources.
package musicapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-musicfox/netease-music/util"
)

const (
	desktop = "https://interfacepc.music.163.com/api/login/qrcode/"
	web     = "https://music.163.com/weapi/"
)

// Client owns one login. The caller serializes operations on a Client.
type Client struct {
	http    *http.Client
	path    string
	session []cookie
	pending string
}

func New() (*Client, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return newClient(filepath.Join(dir, "BiliLine_GUI", "netease", "session"))
}

func newClient(path string) (*Client, error) {
	c := &Client{path: path, http: &http.Client{
		Timeout:       15 * time.Second,
		Transport:     &http.Transport{IdleConnTimeout: 60 * time.Second, ForceAttemptHTTP2: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	if err := c.load(); err != nil {
		return nil, err
	}
	return c, nil
}

var invalidResponse = errors.New("网易云音乐返回的数据无效")

type result struct{ Code int }

func (r result) check() error {
	if r.Code == 200 {
		return nil
	}
	return fmt.Errorf("网易云音乐请求失败（%d）", r.Code)
}

func (c *Client) post(endpoint string, data map[string]string, out any) ([]*http.Cookie, error) {
	qr := strings.HasPrefix(endpoint, desktop)
	if !qr {
		// Only use the library's encoder: its service transport shares a global jar
		// and logs request data and response cookies on business errors.
		data["csrf_token"] = c.value("__csrf")
		data = util.Weapi(data)
	}
	form := url.Values{}
	for k, v := range data {
		form.Set(k, v)
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", "https://music.163.com/")
	req.Header.Set("User-Agent", "BiliLine_GUI/1.0")
	if qr {
		req.Header.Set("X-Os", "pc")
		req.Header.Set("X-Appver", "3.1.42.205594")
	} else {
		req.AddCookie(&http.Cookie{Name: "os", Value: "pc"})
		for _, v := range c.session {
			if v.valid() {
				req.AddCookie(&http.Cookie{Name: v.Name, Value: v.Value})
			}
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("网易云音乐网络请求失败或超时")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("网易云音乐 HTTP %d", resp.StatusCode)
	}
	const maxBody = 32 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody || json.Unmarshal(body, out) != nil {
		return nil, invalidResponse
	}
	return resp.Cookies(), nil
}

func (c *Client) QR() (string, string, error) {
	c.pending = ""
	var r struct {
		result
		Unikey string
	}
	_, err := c.post(desktop+"unikey", map[string]string{"type": "3", "secureCaptcha": ""}, &r)
	if err != nil {
		return "", "", err
	}
	if err = r.check(); err != nil {
		return "", "", err
	}
	if r.Unikey == "" {
		return "", "", invalidResponse
	}
	c.pending = r.Unikey
	return r.Unikey, "https://music.163.com/login?codekey=" + url.QueryEscape(r.Unikey), nil
}

func (c *Client) CheckQR(key string) (int, error) {
	if key == "" || key != c.pending {
		return 800, nil
	}
	var r result
	cookies, err := c.post(desktop+"client/login", map[string]string{"type": "3", "secureCaptcha": "", "key": key}, &r)
	if err != nil {
		return 0, err
	}
	switch r.Code {
	case 800:
		c.pending = ""
	case 801, 802:
	case 803:
		c.pending = ""
		if err = c.save(cookies); err != nil {
			return 0, err
		}
	default:
		return 0, fmt.Errorf("网易云音乐扫码登录失败（%d）", r.Code)
	}
	return r.Code, nil
}

func (c *Client) Profile() (int64, string, error) {
	if c.value("MUSIC_U") == "" {
		return 0, "", nil
	}
	var r struct {
		result
		Profile *struct {
			UserID   int64
			Nickname string
		}
	}
	_, err := c.post(web+"nuser/account/get", map[string]string{}, &r)
	if err != nil {
		return 0, "", err
	}
	if r.Code == 301 || r.Code == 200 && r.Profile == nil {
		return 0, "", c.Logout()
	}
	if err = r.check(); err != nil {
		return 0, "", err
	}
	if r.Profile.UserID <= 0 {
		return 0, "", invalidResponse
	}
	return r.Profile.UserID, r.Profile.Nickname, nil
}

func (c *Client) Logout() error {
	c.pending = ""
	c.session = nil
	if err := os.Remove(c.path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
