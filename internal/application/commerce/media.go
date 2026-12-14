package commerce

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

var ErrInvalidMedia = errors.New("media upload is invalid")
var ErrMediaNotReady = errors.New("media upload is not ready")
var ErrMediaRemovalInReview = errors.New("media removal was submitted for review")

type MediaService struct {
	storage      ports.ObjectStorage
	repository   ports.MediaRepository
	roles        ports.RoleChecker
	permissions  ports.SellerPermissionChecker
	onFinalize   func(domaincommerce.MediaRecord)
	onInvalidate func(int64)
}

func (s *MediaService) SetOnMediaFinalized(fn func(domaincommerce.MediaRecord)) {
	s.onFinalize = fn
}

func (s *MediaService) SetOnMediaInvalidated(fn func(int64)) {
	s.onInvalidate = fn
}

func NewMediaService(storage ports.ObjectStorage, repository ports.MediaRepository, roleCheckers ...ports.RoleChecker) *MediaService {
	service := &MediaService{storage: storage, repository: repository}
	if len(roleCheckers) > 0 {
		service.roles = roleCheckers[0]
		if checker, ok := roleCheckers[0].(ports.SellerPermissionChecker); ok {
			service.permissions = checker
		}
	}
	return service
}

func (s *MediaService) PrepareUpload(ctx context.Context, sellerOwnerID, productID int64, contentType string, byteSize int64) (domaincommerce.MediaUpload, error) {
	if sellerOwnerID <= 0 || productID <= 0 || byteSize <= 0 || byteSize > 25<<20 || !allowedMediaType(contentType) || s.storage == nil || s.repository == nil || !s.canManageProduct(ctx, sellerOwnerID) {
		return domaincommerce.MediaUpload{}, ErrInvalidMedia
	}
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return domaincommerce.MediaUpload{}, err
	}
	objectKey := fmt.Sprintf("products/%d/%s", sellerOwnerID, hex.EncodeToString(bytes))
	mediaID, err := s.repository.PrepareUpload(ctx, sellerOwnerID, productID, objectKey, contentType, byteSize)
	if err != nil {
		return domaincommerce.MediaUpload{}, err
	}
	return domaincommerce.MediaUpload{ID: mediaID, ProductID: productID, ObjectKey: objectKey, ContentType: contentType, MaxBytes: 25 << 20, UploadURL: fmt.Sprintf("/api/v1/seller/products/media-upload/%d", mediaID), ExpiresAtUnix: time.Now().Add(15 * time.Minute).Unix()}, nil
}

func (s *MediaService) UploadObject(ctx context.Context, sellerOwnerID, mediaID int64, contentType string, byteSize int64, body io.Reader) error {
	lifecycle, _, err := s.lifecycle()
	if err != nil || sellerOwnerID <= 0 || mediaID <= 0 || byteSize <= 0 || byteSize > 25<<20 || body == nil || !allowedMediaType(contentType) || !s.canManageProduct(ctx, sellerOwnerID) {
		return ErrInvalidMedia
	}
	record, err := lifecycle.GetOwnedMedia(ctx, sellerOwnerID, mediaID)
	if err != nil {
		return err
	}
	if record.Status != "pending" {
		return ErrMediaNotReady
	}
	if record.ContentType != contentType || record.ByteSize != byteSize {
		return ErrInvalidMedia
	}
	prefixLength := int64(12)
	if byteSize < prefixLength {
		return ErrInvalidMedia
	}
	prefix := make([]byte, prefixLength)
	if _, err := io.ReadFull(body, prefix); err != nil || !matchesMediaSignature(contentType, prefix) {
		return ErrInvalidMedia
	}
	writer, ok := s.storage.(ports.ObjectStorageWriter)
	if !ok {
		return ErrInvalidMedia
	}
	return writer.PutObject(ctx, record.ObjectKey, record.ContentType, record.ByteSize, io.MultiReader(bytes.NewReader(prefix), body))
}

func (s *MediaService) FinalizeUpload(ctx context.Context, sellerOwnerID, mediaID int64) (domaincommerce.MediaRecord, error) {
	lifecycle, reader, err := s.lifecycle()
	if err != nil || sellerOwnerID <= 0 || mediaID <= 0 || !s.canManageProduct(ctx, sellerOwnerID) {
		return domaincommerce.MediaRecord{}, ErrInvalidMedia
	}
	record, err := lifecycle.GetOwnedMedia(ctx, sellerOwnerID, mediaID)
	if err != nil {
		return domaincommerce.MediaRecord{}, err
	}
	if record.Status == "ready" {
		return record, nil
	}
	if record.Status != "pending" {
		return domaincommerce.MediaRecord{}, ErrMediaNotReady
	}
	info, err := reader.InspectObject(ctx, record.ObjectKey)
	if err != nil || info.ByteSize <= 0 || info.ByteSize > 25<<20 || info.ByteSize != record.ByteSize || !allowedMediaType(info.ContentType) || info.ContentType != record.ContentType {
		return domaincommerce.MediaRecord{}, ErrInvalidMedia
	}
	contentReader, ok := s.storage.(ports.ObjectStorageContentReader)
	if !ok {
		return domaincommerce.MediaRecord{}, ErrInvalidMedia
	}
	body, storedInfo, err := contentReader.OpenObject(ctx, record.ObjectKey)
	if err != nil {
		return domaincommerce.MediaRecord{}, ErrInvalidMedia
	}
	defer body.Close()
	prefix := make([]byte, 12)
	if storedInfo.ByteSize != record.ByteSize || storedInfo.ContentType != record.ContentType {
		return domaincommerce.MediaRecord{}, ErrInvalidMedia
	}
	if _, err := io.ReadFull(body, prefix); err != nil || !matchesMediaSignature(record.ContentType, prefix) {
		return domaincommerce.MediaRecord{}, ErrInvalidMedia
	}
	finalized, err := lifecycle.FinalizeMedia(ctx, sellerOwnerID, mediaID, fmt.Sprintf("/media/products/%d", mediaID), info.ContentType, info.ByteSize)
	if err == nil && s.onFinalize != nil && finalized.Status == "ready" && strings.HasPrefix(finalized.ContentType, "image/") {
		s.onFinalize(finalized)
	}
	return finalized, err
}

func (s *MediaService) ResolvePublicURL(ctx context.Context, mediaID int64) (string, error) {
	lifecycle, reader, err := s.lifecycle()
	if err != nil || mediaID <= 0 {
		return "", ErrInvalidMedia
	}
	record, err := lifecycle.GetPublicMedia(ctx, mediaID)
	if err != nil {
		return "", err
	}
	download, err := reader.CreateDownloadURL(ctx, record.ObjectKey, 15*time.Minute)
	if err != nil {
		return "", err
	}
	return download.URL, nil
}

func (s *MediaService) OpenPublicMedia(ctx context.Context, mediaID int64) (io.ReadCloser, ports.ObjectInfo, error) {
	media, err := s.ResolvePublicMedia(ctx, mediaID)
	if err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	return media.Open(ctx)
}

// PublicMedia is a request-scoped, repository-authorized public media record.
// Its fields stay private so callers cannot substitute an arbitrary object key.
type PublicMedia struct {
	record      domaincommerce.MediaRecord
	reader      ports.ObjectStorageContentReader
	derivatives ports.MediaDerivativeRepository
}

// ResolvePublicMedia checks current catalogue visibility without opening the
// original object. Call it for every request before consulting derived bytes.
func (s *MediaService) ResolvePublicMedia(ctx context.Context, mediaID int64) (PublicMedia, error) {
	lifecycle, _, err := s.lifecycle()
	if err != nil || mediaID <= 0 {
		return PublicMedia{}, ErrInvalidMedia
	}
	record, err := lifecycle.GetPublicMedia(ctx, mediaID)
	if err != nil {
		return PublicMedia{}, err
	}
	reader, ok := s.storage.(ports.ObjectStorageContentReader)
	if !ok {
		return PublicMedia{}, ErrInvalidMedia
	}
	derivatives, _ := s.repository.(ports.MediaDerivativeRepository)
	return PublicMedia{record: record, reader: reader, derivatives: derivatives}, nil
}

func (m PublicMedia) OpenDerivative(ctx context.Context, width int) (io.ReadCloser, ports.ObjectInfo, error) {
	if m.derivatives == nil {
		return nil, ports.ObjectInfo{}, ports.ErrNotFound
	}
	derivative, err := m.derivatives.PublicDerivative(ctx, m.record, width)
	if err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	body, info, err := m.reader.OpenObject(ctx, derivative.ObjectKey)
	if err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	if info.ContentType != derivative.ContentType || info.ByteSize != derivative.ByteSize || info.ByteSize <= 0 || info.ByteSize > 1<<20 {
		_ = body.Close()
		return nil, ports.ObjectInfo{}, ErrInvalidMedia
	}
	return body, info, nil
}

// CacheKey binds a derivative to the authorized immutable object identity and
// recorded metadata. A replacement record cannot inherit a former derivative.
func (m PublicMedia) CacheKey() string {
	return fmt.Sprintf("%d/%q/%q/%d/%d", m.record.ID, m.record.ObjectKey, m.record.ContentType, m.record.ByteSize, m.record.CreatedAt.UnixNano())
}

func (m PublicMedia) Info() ports.ObjectInfo {
	return ports.ObjectInfo{ContentType: m.record.ContentType, ByteSize: m.record.ByteSize}
}

func (m PublicMedia) Open(ctx context.Context) (io.ReadCloser, ports.ObjectInfo, error) {
	if m.reader == nil {
		return nil, ports.ObjectInfo{}, ErrInvalidMedia
	}
	body, info, err := m.reader.OpenObject(ctx, m.record.ObjectKey)
	if err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	if info != m.Info() {
		_ = body.Close()
		return nil, ports.ObjectInfo{}, ErrInvalidMedia
	}
	return body, info, nil
}

func (s *MediaService) OpenOwnedMedia(ctx context.Context, actorID, mediaID int64) (io.ReadCloser, ports.ObjectInfo, error) {
	lifecycle, _, err := s.lifecycle()
	if err != nil || actorID <= 0 || mediaID <= 0 || !s.canManageProduct(ctx, actorID) {
		return nil, ports.ObjectInfo{}, ErrInvalidMedia
	}
	record, err := lifecycle.GetOwnedMedia(ctx, actorID, mediaID)
	if err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	reader, ok := s.storage.(ports.ObjectStorageContentReader)
	if !ok {
		return nil, ports.ObjectInfo{}, ErrInvalidMedia
	}
	body, info, err := reader.OpenObject(ctx, record.ObjectKey)
	if err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	if info.ContentType != record.ContentType || info.ByteSize != record.ByteSize {
		_ = body.Close()
		return nil, ports.ObjectInfo{}, ErrInvalidMedia
	}
	return body, info, nil
}

func (s *MediaService) DeleteUpload(ctx context.Context, sellerOwnerID, mediaID int64) error {
	lifecycle, reader, err := s.lifecycle()
	if err != nil || sellerOwnerID <= 0 || mediaID <= 0 || !s.canManageProduct(ctx, sellerOwnerID) {
		return ErrInvalidMedia
	}
	record, err := lifecycle.ClaimOwnedMedia(ctx, sellerOwnerID, mediaID)
	if err != nil {
		return err
	}
	if record.Status == ports.MediaRemovalInReview {
		return ErrMediaRemovalInReview
	}
	if err := reader.DeleteObject(ctx, record.ObjectKey); err != nil {
		_ = lifecycle.RestoreMedia(ctx, record.ID)
		return err
	}
	if err := lifecycle.MarkMediaDeleted(ctx, mediaID); err != nil {
		return err
	}
	if s.onInvalidate != nil {
		s.onInvalidate(mediaID)
	}
	return nil
}

func (s *MediaService) ReorderMedia(ctx context.Context, sellerOwnerID, productID int64, mediaIDs []int64) error {
	if sellerOwnerID <= 0 || productID <= 0 || len(mediaIDs) == 0 || !s.canManageProduct(ctx, sellerOwnerID) {
		return ErrInvalidMedia
	}
	ordering, ok := s.repository.(ports.MediaOrderingRepository)
	if !ok {
		return ErrInvalidMedia
	}
	return ordering.ReorderProductMedia(ctx, sellerOwnerID, productID, mediaIDs)
}

func (s *MediaService) SetPrimaryMedia(ctx context.Context, sellerOwnerID, productID, mediaID int64) (domaincommerce.MediaRecord, error) {
	if sellerOwnerID <= 0 || productID <= 0 || mediaID <= 0 || !s.canManageProduct(ctx, sellerOwnerID) {
		return domaincommerce.MediaRecord{}, ErrInvalidMedia
	}
	ordering, ok := s.repository.(ports.MediaOrderingRepository)
	if !ok {
		return domaincommerce.MediaRecord{}, ErrInvalidMedia
	}
	return ordering.SetPrimaryProductMedia(ctx, sellerOwnerID, productID, mediaID)
}

func (s *MediaService) canManageProduct(ctx context.Context, userID int64) bool {
	if s.roles == nil {
		return true
	}
	allowed, err := s.roles.HasAnyRole(ctx, userID, domainidentity.RoleAdmin, domainidentity.RoleSuperAdmin, domainidentity.RoleSeller)
	if err == nil && allowed {
		return true
	}
	return false
}

func (s *MediaService) CleanupExpired(ctx context.Context, limit int) (int, error) {
	lifecycle, reader, err := s.lifecycle()
	if err != nil {
		return 0, ErrInvalidMedia
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	media, err := lifecycle.ClaimExpiredMedia(ctx, time.Now().Add(-time.Hour), limit)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, record := range media {
		if err := reader.DeleteObject(ctx, record.ObjectKey); err != nil {
			_ = lifecycle.RestoreMedia(ctx, record.ID)
			continue
		}
		if err := lifecycle.MarkMediaDeleted(ctx, record.ID); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

func (s *MediaService) lifecycle() (ports.MediaLifecycleRepository, ports.ObjectStorageReader, error) {
	lifecycle, ok := s.repository.(ports.MediaLifecycleRepository)
	if !ok || s.storage == nil {
		return nil, nil, ErrInvalidMedia
	}
	reader, ok := s.storage.(ports.ObjectStorageReader)
	if !ok {
		return nil, nil, ErrInvalidMedia
	}
	return lifecycle, reader, nil
}

func allowedMediaType(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "image/jpeg" || value == "image/png" || value == "image/webp" || value == "video/mp4" || value == "video/webm"
}

func matchesMediaSignature(contentType string, prefix []byte) bool {
	if len(prefix) < 12 {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "image/jpeg":
		return prefix[0] == 0xff && prefix[1] == 0xd8 && prefix[2] == 0xff
	case "image/png":
		return bytes.Equal(prefix[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	case "image/webp":
		return string(prefix[:4]) == "RIFF" && string(prefix[8:12]) == "WEBP"
	case "video/mp4":
		return string(prefix[4:8]) == "ftyp"
	case "video/webm":
		return bytes.Equal(prefix[:4], []byte{0x1a, 0x45, 0xdf, 0xa3})
	default:
		return false
	}
}
