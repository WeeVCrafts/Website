package photograph

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"time"

	domain "github.com/wecratfs/commerce/internal/domain/commerce"
	"github.com/wecratfs/commerce/internal/ports"
)

type Storage interface {
	ports.ObjectStorageContentReader
	ports.ObjectStorageWriter
}

func Prepare(ctx context.Context, store Storage, repository ports.MediaDerivativeRepository) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	records, err := repository.DerivativeCandidates(ctx, 6)
	if err != nil {
		return err
	}
	for _, media := range records {
		if err := PrepareRecord(ctx, store, repository, media); err != nil {
			return err
		}
	}
	return nil
}

// PrepareRecord generates all missing or outdated responsive image variants for
// one public product photograph without blocking upload responses.
func PrepareRecord(ctx context.Context, store Storage, repository ports.MediaDerivativeRepository, media domain.MediaRecord) error {
	if media.ByteSize <= 0 || media.ByteSize > 25<<20 || !strings.HasPrefix(media.ContentType, "image/") {
		return nil
	}
	preferWebP := SupportsWebP()
	pendingWidths := make([]int, 0, 4)
	for _, width := range []int{320, 480, 640, 960} {
		existing, err := repository.PublicDerivative(ctx, media, width)
		if err == nil && (!preferWebP || existing.ContentType == "image/webp" || strings.HasPrefix(existing.ObjectKey, "products/derived/v2/")) {
			continue
		}
		pendingWidths = append(pendingWidths, width)
	}
	if len(pendingWidths) == 0 {
		return nil
	}

	body, info, err := store.OpenObject(ctx, media.ObjectKey)
	if err != nil {
		return fmt.Errorf("image source unavailable")
	}
	data, readErr := io.ReadAll(io.LimitReader(body, media.ByteSize+1))
	_ = body.Close()
	if readErr != nil || info.ByteSize != media.ByteSize || info.ContentType != media.ContentType || int64(len(data)) != media.ByteSize {
		return fmt.Errorf("image source metadata mismatch")
	}

	version := "v1"
	if preferWebP {
		version = "v2"
	}
	identity := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%s/%s/%d", version, media.ID, media.ObjectKey, media.ContentType, media.ByteSize)))
	for _, width := range pendingWidths {
		resized, contentType, err := ResizeVariant(data, width, 80, preferWebP)
		if err != nil {
			continue
		}
		if len(resized) >= len(data) && (contentType == media.ContentType || !preferWebP) {
			resized = data
			contentType = media.ContentType
		}
		if len(resized) > 1<<20 {
			continue
		}
		key := fmt.Sprintf("products/derived/%x/%d", identity, width)
		if preferWebP {
			key = fmt.Sprintf("products/derived/v2/%x/%d", identity, width)
		}
		if err := store.PutObject(ctx, key, contentType, int64(len(resized)), bytes.NewReader(resized)); err != nil {
			return fmt.Errorf("image derivative storage unavailable")
		}
		if err := repository.SaveDerivative(ctx, ports.MediaDerivative{MediaID: media.ID, Width: width, SourceKey: media.ObjectKey, SourceType: media.ContentType, SourceBytes: media.ByteSize, ObjectKey: key, ContentType: contentType, ByteSize: int64(len(resized))}); err != nil {
			return err
		}
	}
	return nil
}
