package commerce

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	domaincommerce "github.com/wecratfs/commerce/internal/domain/commerce"
	domainidentity "github.com/wecratfs/commerce/internal/domain/identity"
	"github.com/wecratfs/commerce/internal/ports"
)

const (
	maxSupportAttachments      = 3
	maxSupportImageSize        = 10 << 20
	maxSupportVideoSize        = 200 << 20
	maxSupportAttachmentSniff  = 4096
)

var ErrInvalidSupportAttachment = errors.New("support attachment is invalid")

type SupportAttachmentService struct {
	storage    ports.ObjectStorage
	repository ports.SupportAttachmentRepository
	roles      ports.RoleChecker
}

func NewSupportAttachmentService(storage ports.ObjectStorage, repository ports.SupportAttachmentRepository, roles ports.RoleChecker) *SupportAttachmentService {
	return &SupportAttachmentService{storage: storage, repository: repository, roles: roles}
}

// Validate checks every selected file before a ticket or reply is persisted.
// Store repeats the check because it is also the boundary used by callers
// outside the HTTP transport.
func (s *SupportAttachmentService) Validate(headers []*multipart.FileHeader) error {
	if len(headers) > maxSupportAttachments {
		return ErrInvalidSupportAttachment
	}
	for _, header := range headers {
		if header == nil || header.Size <= 0 || header.Size > maxSupportVideoSize {
			return ErrInvalidSupportAttachment
		}
		file, err := header.Open()
		if err != nil {
			return ErrInvalidSupportAttachment
		}
		_, _, readErr := sniffSupportAttachment(file, header.Size)
		_ = file.Close()
		if readErr != nil {
			return readErr
		}
	}
	return nil
}

// HasVideo reports whether headers include at least one validated MP4, MOV, or WebM video attachment.
func (s *SupportAttachmentService) HasVideo(headers []*multipart.FileHeader) bool {
	if err := s.Validate(headers); err != nil {
		return false
	}
	for _, header := range headers {
		file, err := header.Open()
		if err != nil {
			return false
		}
		_, contentType, readErr := sniffSupportAttachment(file, header.Size)
		_ = file.Close()
		if readErr == nil && strings.HasPrefix(contentType, "video/") {
			return true
		}
	}
	return false
}

func (s *SupportAttachmentService) Store(ctx context.Context, actorID, ticketID, messageID int64, headers []*multipart.FileHeader) error {
	if len(headers) == 0 {
		return nil
	}
	if err := s.Validate(headers); err != nil {
		return err
	}
	writer, ok := s.storage.(ports.ObjectStorageWriter)
	if !ok || s.repository == nil || actorID <= 0 || ticketID <= 0 {
		return ErrInvalidSupportAttachment
	}
	if err := s.authorizeTicket(ctx, actorID, ticketID); err != nil {
		return err
	}
	for _, header := range headers {
		file, err := header.Open()
		if err != nil {
			return ErrInvalidSupportAttachment
		}
		head, contentType, readErr := sniffSupportAttachment(file, header.Size)
		if readErr != nil {
			_ = file.Close()
			return readErr
		}
		key, keyErr := supportAttachmentKey(actorID)
		if keyErr != nil {
			_ = file.Close()
			return keyErr
		}
		stream := io.LimitReader(io.MultiReader(bytes.NewReader(head), file), header.Size)
		putErr := writer.PutObject(ctx, key, contentType, header.Size, stream)
		_ = file.Close()
		if putErr != nil {
			return fmt.Errorf("store support attachment: %w", putErr)
		}
		if _, err := s.repository.CreateSupportAttachment(ctx, ticketID, messageID, actorID, filepath.Base(header.Filename), contentType, header.Size, key); err != nil {
			if reader, ok := s.storage.(ports.ObjectStorageReader); ok {
				_ = reader.DeleteObject(ctx, key)
			}
			return err
		}
	}
	return nil
}

func (s *SupportAttachmentService) List(ctx context.Context, ticketID int64) ([]domaincommerce.SupportAttachment, error) {
	if s.repository == nil || ticketID <= 0 {
		return nil, ErrInvalidSupportAttachment
	}
	return s.repository.ListSupportAttachments(ctx, ticketID)
}

func (s *SupportAttachmentService) Open(ctx context.Context, actorID, attachmentID int64) (io.ReadCloser, ports.ObjectInfo, error) {
	if s.repository == nil || actorID <= 0 || attachmentID <= 0 {
		return nil, ports.ObjectInfo{}, ErrInvalidSupportAttachment
	}
	attachment, err := s.repository.GetSupportAttachment(ctx, attachmentID)
	if err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	if err := s.authorizeTicket(ctx, actorID, attachment.TicketID); err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	reader, ok := s.storage.(ports.ObjectStorageContentReader)
	if !ok {
		return nil, ports.ObjectInfo{}, ErrInvalidSupportAttachment
	}
	body, info, err := reader.OpenObject(ctx, attachment.ObjectKey)
	if err != nil {
		return nil, ports.ObjectInfo{}, err
	}
	return body, info, nil
}

func (s *SupportAttachmentService) authorizeTicket(ctx context.Context, actorID, ticketID int64) error {
	owned, err := s.repository.OwnsSupportTicket(ctx, actorID, ticketID)
	if err != nil {
		return err
	}
	if owned {
		return nil
	}
	if s.roles != nil {
		allowed, err := s.roles.HasAnyRole(ctx, actorID, domainidentity.RoleAdmin, domainidentity.RoleSuperAdmin)
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}
	return ports.ErrForbidden
}

func sniffSupportAttachment(file multipart.File, declaredSize int64) ([]byte, string, error) {
	if declaredSize <= 0 || declaredSize > maxSupportVideoSize {
		return nil, "", ErrInvalidSupportAttachment
	}
	head := make([]byte, int(min(declaredSize, maxSupportAttachmentSniff)))
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, "", ErrInvalidSupportAttachment
	}
	head = head[:n]
	if len(head) == 0 {
		return nil, "", ErrInvalidSupportAttachment
	}
	contentType := detectSupportMediaType(head)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp":
		if declaredSize > maxSupportImageSize {
			return nil, "", ErrInvalidSupportAttachment
		}
		return head, contentType, nil
	case "video/mp4", "video/quicktime", "video/webm":
		return head, contentType, nil
	default:
		return nil, "", ErrInvalidSupportAttachment
	}
}

func detectSupportMediaType(sample []byte) string {
	kind := http.DetectContentType(sample)
	if len(sample) >= 12 && string(sample[4:8]) == "ftyp" {
		kind = "video/mp4"
		if string(sample[8:12]) == "qt  " {
			kind = "video/quicktime"
		}
	}
	if len(sample) >= 4 && string(sample[:4]) == "\x1a\x45\xdf\xa3" && strings.Contains(string(sample), "webm") {
		kind = "video/webm"
	}
	if len(sample) >= 12 && string(sample[:4]) == "RIFF" && string(sample[8:12]) == "WEBP" {
		kind = "image/webp"
	}
	return kind
}

func supportAttachmentKey(actorID int64) (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return fmt.Sprintf("support/%d/%s", actorID, hex.EncodeToString(buffer)), nil
}
