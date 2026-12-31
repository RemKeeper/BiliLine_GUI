// Package biliapi accesses Bilibili's web API with a private, QR-authorized session.
package biliapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

const (
	api      = "https://api.bilibili.com"
	passport = "https://passport.bilibili.com/x/passport-login/web/qrcode/"
	navPath  = "/x/web-interface/nav"
)

var invalidResponse = errors.New("哔哩哔哩返回的数据无效")

// Client owns one login. The caller serializes operations on a Client.
type Client struct {
	http          *http.Client
	path, pending string
	loginJar      http.CookieJar
	mixin         string
	keyExpires    time.Time
}

func New() (*Client, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return newClient(filepath.Join(dir, "BiliLine_GUI", "bilibili", "session"))
}

func newClient(path string) (*Client, error) {
	jar, _ := cookiejar.New(nil)
	c := &Client{path: path, http: &http.Client{
		Jar: jar, Timeout: 15 * time.Second,
		Transport:     &http.Transport{IdleConnTimeout: 60 * time.Second, ForceAttemptHTTP2: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	if err := c.load(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) get(path string, params url.Values, signed bool, data any) error {
	query := params.Encode()
	if signed {
		key, err := c.signingKey()
		if err != nil {
			return err
		}
		query = signQuery(params, key, time.Now().Unix())
	}
	_, err := request(c.http, api+path, query, data)
	return err
}

func request(client *http.Client, endpoint, query string, data any) ([]*http.Cookie, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, invalidResponse
	}
	req.URL.RawQuery = query
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("User-Agent", "BiliLine_GUI/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("哔哩哔哩网络请求失败或超时")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("哔哩哔哩 HTTP %d", resp.StatusCode)
	}
	var envelope struct {
		Code *int
		Data json.RawMessage
	}
	const limit = 32 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit || json.Unmarshal(body, &envelope) != nil || envelope.Code == nil {
		return nil, invalidResponse
	}
	// Anonymous nav responses still carry the public WBI image URLs.
	if *envelope.Code == -101 && endpoint == api+navPath {
		if len(envelope.Data) == 0 {
			return nil, nil
		}
	} else if *envelope.Code != 0 {
		return nil, fmt.Errorf("哔哩哔哩请求失败（%d）", *envelope.Code)
	}
	if json.Unmarshal(envelope.Data, data) != nil {
		return nil, invalidResponse
	}
	return resp.Cookies(), nil
}

type navInfo struct {
	IsLogin bool
	Mid     int64
	Uname   string
	Images  struct {
		Image string `json:"img_url"`
		Sub   string `json:"sub_url"`
	} `json:"wbi_img"`
}

func (c *Client) Profile() (int64, string, error) {
	var nav navInfo
	if err := c.get(navPath, nil, false, &nav); err != nil {
		return 0, "", err
	}
	if !nav.IsLogin {
		return 0, "", nil
	}
	if nav.Mid <= 0 {
		return 0, "", invalidResponse
	}
	return nav.Mid, nav.Uname, nil
}
