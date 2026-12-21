// Local-only probe for the disposable QA network.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/wecratfs/commerce/internal/adapters/storage"
)

func require(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	if os.Getenv("S3_ADDR") != "garage:3900" || os.Getenv("WECRATFS_PUBLIC_URL") != "http://127.0.0.1:19080" || os.Getenv("WECRATFS_PAYMENT_MODE") != "local" {
		log.Fatal("QA only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	s, err := storage.NewS3WithCARegion("garage:3900", os.Getenv("S3_ACCESS_KEY"), os.Getenv("S3_SECRET_KEY"), "wecratfs-media", false, "", "garage")
	require(err)
	require(s.CheckHealth(ctx))
	var nonce [16]byte
	_, err = rand.Read(nonce[:])
	require(err)
	key := fmt.Sprintf("avatars/1/%x", nonce)
	pixel, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	require(err)
	data := string(pixel)
	require(s.PutObject(ctx, key, "image/png", int64(len(data)), strings.NewReader(data)))
	r, _, err := s.OpenObject(ctx, key)
	require(err)
	v, err := io.ReadAll(io.LimitReader(r, 128))
	require(err)
	require(r.Close())
	require(s.DeleteObject(ctx, key))
	if string(v) != data {
		log.Fatal("object mismatch")
	}
	// Restore the saved bytes under a new key. A still-live original cannot
	// satisfy the check, even on storage with delayed deletes.
	nonce[0] ^= 1
	restoreKey := fmt.Sprintf("avatars/1/%x", nonce)
	require(s.PutObject(ctx, restoreKey, "image/png", int64(len(v)), bytes.NewReader(v)))
	restored, _, err := s.OpenObject(ctx, restoreKey)
	require(err)
	restoredBytes, readErr := io.ReadAll(io.LimitReader(restored, 128))
	closeErr := restored.Close()
	require(s.DeleteObject(ctx, restoreKey))
	require(readErr)
	require(closeErr)
	if sha256.Sum256(pixel) != sha256.Sum256(restoredBytes) {
		log.Fatal("restored object mismatch")
	}
	fmt.Println("Garage write, restore, checksum and cleanup passed")
	client := http.Client{Timeout: 10 * time.Second}
	for _, url := range []string{"http://mailpit:8025/api/v1/info", "http://meilisearch:7700/indexes/products/stats"} {
		res, err := client.Get(url)
		require(err)
		if res.StatusCode != 200 {
			log.Fatal(url, res.Status)
		}
		if strings.Contains(url, "meilisearch") {
			var stats struct {
				Count int `json:"numberOfDocuments"`
			}
			require(json.NewDecoder(res.Body).Decode(&stats))
			if stats.Count < 1 {
				log.Fatal("empty index")
			}
			fmt.Printf("Indexed products: %d\n", stats.Count)
		}
		require(res.Body.Close())
		fmt.Println(url, res.Status)
	}
}
