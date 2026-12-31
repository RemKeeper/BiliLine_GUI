package biliapi

import (
	"crypto/md5"
	"encoding/hex"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

func imageKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	name := path.Base(u.Path)
	return strings.TrimSuffix(name, path.Ext(name))
}

func (c *Client) signingKey() (string, error) {
	if time.Now().Before(c.keyExpires) {
		return c.mixin, nil
	}
	var nav navInfo
	if err := c.get(navPath, nil, false, &nav); err != nil {
		return "", err
	}
	img, sub := imageKey(nav.Images.Image), imageKey(nav.Images.Sub)
	if len(img) != 32 || len(sub) != 32 {
		return "", invalidResponse
	}
	keys := img + sub
	// The web API specifies these 32 positions in the public image filenames.
	order := [...]int{46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13}
	var mixin [32]byte
	for i, j := range order {
		mixin[i] = keys[j]
	}
	c.mixin = string(mixin[:])
	c.keyExpires = time.Now().Add(time.Hour)
	return c.mixin, nil
}

func signQuery(params url.Values, key string, timestamp int64) string {
	q := url.Values{}
	filter := strings.NewReplacer("!", "", "'", "", "(", "", ")", "", "*", "")
	for k, values := range params {
		for _, v := range values {
			q.Add(k, filter.Replace(v))
		}
	}
	q.Set("wts", strconv.FormatInt(timestamp, 10))
	query := strings.ReplaceAll(q.Encode(), "+", "%20")
	digest := md5.Sum([]byte(query + key))
	return query + "&w_rid=" + hex.EncodeToString(digest[:])
}
