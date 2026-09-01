package rpaassistant

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"trace-browser/backend/internal/rpaassistant/provider"
	"trace-browser/backend/internal/rpaassistant/store"
)

const imageAuthorizationTTL = 10 * time.Minute
const transientImageMax = 32
const imageAuthorizationMaxActiveBytes = 32 << 20
const imageAuthorizationMaxPerSession = 2

type transientImageEntry struct {
	image     ScreenshotImage
	expiresAt time.Time
}

type AuthorizedImage struct {
	SourceKind  string `json:"sourceKind"`
	ReferenceID string `json:"referenceId"`
	ImageSHA256 string `json:"imageSha256"`
	MIME        string `json:"mime"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	SizeBytes   int    `json:"sizeBytes"`
	ImageBytes  []byte `json:"-"`
}

type ImageAuthorization struct {
	AuthorizationID string            `json:"authorizationId"`
	SessionID       string            `json:"sessionId"`
	RequestID       string            `json:"requestId"`
	SnapshotID      string            `json:"snapshotId,omitempty"`
	WorkflowID      string            `json:"-"`
	Images          []AuthorizedImage `json:"images"`
	ExpiresAt       time.Time         `json:"expiresAt"`
}

type ImageAuthorizations struct {
	mu              sync.Mutex
	now             func() time.Time
	newID           func() (string, error)
	schedule        func(time.Duration, func())
	shutdown        bool
	revocationEpoch uint64
	attachments     *AttachmentService
	available       map[string]ImageAuthorization
	transient       map[string]transientImageEntry
}

type ScreenshotAuthorizations = ImageAuthorizations

func NewImageAuthorizations(attachments *AttachmentService) *ImageAuthorizations {
	return &ImageAuthorizations{
		now: time.Now,
		newID: func() (string, error) {
			value := make([]byte, 24)
			if _, err := rand.Read(value); err != nil {
				return "", err
			}
			return "image-" + hex.EncodeToString(value), nil
		},
		schedule:    func(delay time.Duration, callback func()) { time.AfterFunc(delay, callback) },
		attachments: attachments, available: map[string]ImageAuthorization{}, transient: map[string]transientImageEntry{},
	}
}

func NewScreenshotAuthorizations() *ImageAuthorizations { return NewImageAuthorizations(nil) }

func (s *ImageAuthorizations) SetAttachmentService(attachments *AttachmentService) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.attachments = attachments
	s.revocationEpoch++
	s.mu.Unlock()
}

func (s *ImageAuthorizations) RegisterSnapshot(input ScreenshotImage) (ScreenshotAuthorization, error) {
	input.SnapshotID = strings.TrimSpace(input.SnapshotID)
	input.ProfileID = strings.TrimSpace(input.ProfileID)
	input.TargetID = strings.TrimSpace(input.TargetID)
	input.ImageSHA256 = strings.ToLower(strings.TrimSpace(input.ImageSHA256))
	input.MIME = strings.ToLower(strings.TrimSpace(input.MIME))
	metadata := screenshotFromImage(AuthorizedImage{
		SourceKind: "page_screenshot", ReferenceID: input.SnapshotID, ImageSHA256: input.ImageSHA256, MIME: input.MIME,
		Width: input.Width, Height: input.Height, SizeBytes: len(input.ImageBytes), ImageBytes: input.ImageBytes,
	})
	metadata.SnapshotID = input.SnapshotID
	if input.SnapshotID == "" || input.ProfileID == "" || input.TargetID == "" {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot snapshot scope is invalid", false, nil)
	}
	if err := validateAuthorizedImage(authorizedFromScreenshot(metadata)); err != nil {
		return ScreenshotAuthorization{}, err
	}
	digest := sha256.Sum256(input.ImageBytes)
	if hex.EncodeToString(digest[:]) != input.ImageSHA256 {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot SHA-256 does not match backend image bytes", false, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization is unavailable", false, nil)
	}
	s.expireLocked()
	s.deleteTransientLocked(input.SnapshotID)
	stored := input
	stored.ImageBytes = append([]byte(nil), input.ImageBytes...)
	expiresAt := s.now().UTC().Add(imageAuthorizationTTL)
	snapshotID := input.SnapshotID
	s.transient[snapshotID] = transientImageEntry{image: stored, expiresAt: expiresAt}
	s.revocationEpoch++
	s.enforceTransientLimitLocked(snapshotID)
	s.schedule(expiresAt.Sub(s.now()), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if entry, ok := s.transient[snapshotID]; ok && !entry.expiresAt.After(s.now()) {
			s.deleteTransientLocked(snapshotID)
		}
	})
	metadata.ImageBytes = nil
	return metadata, nil
}

func (s *ImageAuthorizations) IssueImages(ctx context.Context, requestID, sessionID, snapshotID string, attachmentIDs []string) (ImageAuthorization, error) {
	return s.IssueWorkflowImages(ctx, requestID, sessionID, "", snapshotID, attachmentIDs)
}

func (s *ImageAuthorizations) IssueWorkflowImages(ctx context.Context, requestID, sessionID, workflowID, snapshotID string, attachmentIDs []string) (ImageAuthorization, error) {
	if s == nil {
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization is unavailable", false, nil)
	}
	requestID, sessionID, workflowID, snapshotID = strings.TrimSpace(requestID), strings.TrimSpace(sessionID), strings.TrimSpace(workflowID), strings.TrimSpace(snapshotID)
	if requestID == "" || len(requestID) > 128 || len(sessionID) > 128 || len(workflowID) > 128 || len(snapshotID) > 256 || len(attachmentIDs) > 4 {
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization scope is invalid", false, nil)
	}
	s.mu.Lock()
	if s.shutdown {
		s.mu.Unlock()
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization is unavailable", false, nil)
	}
	s.expireLocked()
	revocationEpoch := s.revocationEpoch
	var snapshot *ScreenshotImage
	if snapshotID != "" {
		entry, ok := s.transient[snapshotID]
		if !ok {
			s.mu.Unlock()
			return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Snapshot-bound screenshot is unavailable", false, nil)
		}
		copy := entry.image
		copy.ImageBytes = append([]byte(nil), entry.image.ImageBytes...)
		snapshot = &copy
	}
	attachments := s.attachments
	s.mu.Unlock()

	images := make([]AuthorizedImage, 0, len(attachmentIDs)+1)
	if snapshot != nil {
		images = append(images, AuthorizedImage{
			SourceKind: "page_screenshot", ReferenceID: snapshot.SnapshotID, ImageSHA256: snapshot.ImageSHA256, MIME: snapshot.MIME,
			Width: snapshot.Width, Height: snapshot.Height, SizeBytes: len(snapshot.ImageBytes), ImageBytes: snapshot.ImageBytes,
		})
	}
	if len(images)+len(attachmentIDs) > 4 || len(attachmentIDs) > 0 && (sessionID == "" || attachments == nil) {
		zeroAuthorizedImages(images)
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Selected image attachments are unavailable", false, nil)
	}
	if len(attachmentIDs) > 0 && workflowID != "" {
		if err := attachments.ValidateWorkflow(ctx, sessionID, workflowID); err != nil {
			zeroAuthorizedImages(images)
			return ImageAuthorization{}, NewError(CodeSessionWorkflowMismatch, "Selected images belong to another workflow", false, err)
		}
	}
	seen := make(map[string]struct{}, len(attachmentIDs))
	for _, attachmentID := range attachmentIDs {
		attachmentID = strings.TrimSpace(attachmentID)
		if attachmentID == "" {
			zeroAuthorizedImages(images)
			return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Selected image attachment is invalid", false, nil)
		}
		if _, duplicate := seen[attachmentID]; duplicate {
			zeroAuthorizedImages(images)
			return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Selected image attachment is duplicated", false, nil)
		}
		seen[attachmentID] = struct{}{}
		meta, err := attachments.GetAttachment(ctx, sessionID, attachmentID)
		if err != nil {
			zeroAuthorizedImages(images)
			if errors.Is(err, store.ErrAttachmentExpired) {
				return ImageAuthorization{}, NewError(CodeAttachmentExpired, "Selected image attachment has expired", false, err)
			}
			return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Selected image attachment is unavailable", false, err)
		}
		loaded, err := attachments.LoadImage(ctx, sessionID, attachmentID)
		if err != nil {
			zeroAuthorizedImages(images)
			if errors.Is(err, store.ErrAttachmentExpired) {
				return ImageAuthorization{}, NewError(CodeAttachmentExpired, "Selected image attachment has expired", false, err)
			}
			return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Selected image attachment could not be opened", false, err)
		}
		images = append(images, AuthorizedImage{
			SourceKind: meta.SourceKind, ReferenceID: meta.AttachmentID, ImageSHA256: meta.SHA256, MIME: loaded.MIME,
			Width: meta.Width, Height: meta.Height, SizeBytes: len(loaded.Bytes), ImageBytes: loaded.Bytes,
		})
	}
	if len(images) == 0 {
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization contains no images", false, nil)
	}
	for _, image := range images {
		if err := validateAuthorizedImage(image); err != nil {
			zeroAuthorizedImages(images)
			return ImageAuthorization{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown || s.revocationEpoch != revocationEpoch || ctx.Err() != nil {
		zeroAuthorizedImages(images)
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization scope changed while images were loading", true, nil)
	}
	for id, current := range s.available {
		if current.RequestID == requestID {
			s.deleteAuthorizationLocked(id)
		}
	}
	if !s.fitsAuthorizationBudgetLocked(sessionID, images) {
		zeroAuthorizedImages(images)
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization capacity was reached", true, nil)
	}
	id, err := s.newID()
	if err != nil {
		zeroAuthorizedImages(images)
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization could not be created", true, err)
	}
	if _, exists := s.available[id]; strings.TrimSpace(id) == "" || exists {
		zeroAuthorizedImages(images)
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization ID is invalid or duplicated", false, nil)
	}
	authorization := ImageAuthorization{
		AuthorizationID: id, SessionID: sessionID, RequestID: requestID, SnapshotID: snapshotID, WorkflowID: workflowID,
		Images: images, ExpiresAt: s.now().UTC().Add(imageAuthorizationTTL),
	}
	s.available[id] = authorization
	s.schedule(authorization.ExpiresAt.Sub(s.now()), func() {
		s.mu.Lock()
		s.expireLocked()
		s.mu.Unlock()
	})
	return publicImageAuthorization(authorization), nil
}

func (s *ImageAuthorizations) ConsumeImages(authorizationID, sessionID, requestID, snapshotID string) (ImageAuthorization, error) {
	return s.ConsumeWorkflowImages(authorizationID, sessionID, "", requestID, snapshotID)
}

func (s *ImageAuthorizations) ConsumeWorkflowImages(authorizationID, sessionID, workflowID, requestID, snapshotID string) (ImageAuthorization, error) {
	if s == nil || strings.TrimSpace(authorizationID) == "" {
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization is required", false, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked()
	authorization, ok := s.available[strings.TrimSpace(authorizationID)]
	if !ok {
		return ImageAuthorization{}, NewError(CodeScreenshotConsumed, "Image authorization is missing, expired, revoked, or already used", false, nil)
	}
	delete(s.available, authorization.AuthorizationID)
	if authorization.RequestID != strings.TrimSpace(requestID) || authorization.SnapshotID != "" && authorization.SnapshotID != strings.TrimSpace(snapshotID) || authorization.SessionID != "" && authorization.SessionID != strings.TrimSpace(sessionID) || authorization.WorkflowID != "" && authorization.WorkflowID != strings.TrimSpace(workflowID) {
		zeroAuthorizedImages(authorization.Images)
		return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Image authorization scope does not match this request", false, nil)
	}
	for _, image := range authorization.Images {
		digest := sha256.Sum256(image.ImageBytes)
		if hex.EncodeToString(digest[:]) != image.ImageSHA256 {
			zeroAuthorizedImages(authorization.Images)
			return ImageAuthorization{}, NewError(CodeScreenshotUnauthorized, "Authorized image digest changed", false, nil)
		}
	}
	return authorization, nil
}

func (s *ImageAuthorizations) Issue(requestID, snapshotID string) (ScreenshotAuthorization, error) {
	authorization, err := s.IssueImages(context.Background(), requestID, "", snapshotID, nil)
	if err != nil {
		return ScreenshotAuthorization{}, err
	}
	result := screenshotFromImage(authorization.Images[0])
	result.AuthorizationID, result.RequestID, result.SnapshotID, result.ExpiresAt = authorization.AuthorizationID, authorization.RequestID, authorization.SnapshotID, authorization.ExpiresAt
	return result, nil
}

func (s *ImageAuthorizations) Consume(authorizationID, requestID, snapshotID string) (ScreenshotAuthorization, error) {
	authorization, err := s.ConsumeImages(authorizationID, "", requestID, snapshotID)
	if err != nil {
		return ScreenshotAuthorization{}, err
	}
	if len(authorization.Images) != 1 {
		zeroAuthorizedImages(authorization.Images)
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot authorization contains multiple images", false, nil)
	}
	result := screenshotFromImage(authorization.Images[0])
	result.AuthorizationID, result.RequestID, result.SnapshotID, result.ExpiresAt = authorization.AuthorizationID, authorization.RequestID, authorization.SnapshotID, authorization.ExpiresAt
	return result, nil
}

func (s *ImageAuthorizations) Revoke(authorizationID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, exists := s.available[strings.TrimSpace(authorizationID)]
	s.revocationEpoch++
	s.deleteAuthorizationLocked(strings.TrimSpace(authorizationID))
	return exists
}

func (s *ImageAuthorizations) RevokeRequest(requestID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revocationEpoch++
	for id, authorization := range s.available {
		if authorization.RequestID == strings.TrimSpace(requestID) {
			s.deleteAuthorizationLocked(id)
		}
	}
}

func (s *ImageAuthorizations) RevokeSnapshot(snapshotID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revocationEpoch++
	snapshotID = strings.TrimSpace(snapshotID)
	s.deleteTransientLocked(snapshotID)
	for id, authorization := range s.available {
		if authorization.SnapshotID == snapshotID {
			s.deleteAuthorizationLocked(id)
		}
	}
}

func (s *ImageAuthorizations) RevokeTarget(profileID, targetID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revocationEpoch++
	profileID, targetID = strings.TrimSpace(profileID), strings.TrimSpace(targetID)
	for snapshotID, entry := range s.transient {
		if entry.image.ProfileID == profileID && (targetID == "" || entry.image.TargetID == targetID) {
			s.deleteTransientLocked(snapshotID)
			for id, authorization := range s.available {
				if authorization.SnapshotID == snapshotID {
					s.deleteAuthorizationLocked(id)
				}
			}
		}
	}
}

func (s *ImageAuthorizations) RevokeAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revocationEpoch++
	s.clearLocked()
}

func (s *ImageAuthorizations) Shutdown() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shutdown = true
	s.revocationEpoch++
	s.clearLocked()
}

func (s *ImageAuthorizations) expireLocked() {
	now := s.now()
	for id, authorization := range s.available {
		if !authorization.ExpiresAt.After(now) {
			s.deleteAuthorizationLocked(id)
		}
	}
	for id, image := range s.transient {
		if !image.expiresAt.After(now) {
			s.deleteTransientLocked(id)
		}
	}
}

func (s *ImageAuthorizations) clearLocked() {
	for id := range s.available {
		s.deleteAuthorizationLocked(id)
	}
	for id := range s.transient {
		s.deleteTransientLocked(id)
	}
}

func (s *ImageAuthorizations) deleteAuthorizationLocked(id string) {
	if authorization, ok := s.available[id]; ok {
		zeroAuthorizedImages(authorization.Images)
		delete(s.available, id)
	}
}

func (s *ImageAuthorizations) deleteTransientLocked(id string) {
	if image, ok := s.transient[id]; ok {
		zeroBytes(image.image.ImageBytes)
		delete(s.transient, id)
		s.revocationEpoch++
	}
}

func (s *ImageAuthorizations) fitsAuthorizationBudgetLocked(sessionID string, images []AuthorizedImage) bool {
	totalBytes, sessionCount := 0, 0
	for _, authorization := range s.available {
		if sessionID != "" && authorization.SessionID == sessionID {
			sessionCount++
		}
		for _, image := range authorization.Images {
			totalBytes += image.SizeBytes
		}
	}
	for _, image := range images {
		totalBytes += image.SizeBytes
	}
	return totalBytes <= imageAuthorizationMaxActiveBytes && (sessionID == "" || sessionCount < imageAuthorizationMaxPerSession)
}

func (s *ImageAuthorizations) enforceTransientLimitLocked(keepID string) {
	if len(s.transient) <= transientImageMax {
		return
	}
	ids := make([]string, 0, len(s.transient))
	for id := range s.transient {
		if id != keepID {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := s.transient[ids[i]], s.transient[ids[j]]
		if !left.expiresAt.Equal(right.expiresAt) {
			return left.expiresAt.Before(right.expiresAt)
		}
		return ids[i] < ids[j]
	})
	for len(s.transient) > transientImageMax && len(ids) > 0 {
		id := ids[0]
		ids = ids[1:]
		s.deleteTransientLocked(id)
	}
}

func validateAuthorizedImage(input AuthorizedImage) error {
	input.ImageSHA256 = strings.ToLower(strings.TrimSpace(input.ImageSHA256))
	input.MIME = strings.ToLower(strings.TrimSpace(input.MIME))
	if input.ReferenceID == "" || len(input.ReferenceID) > 256 || len(input.ImageSHA256) != 64 {
		return NewError(CodeScreenshotUnauthorized, "Image reference or SHA-256 is invalid", false, nil)
	}
	if _, err := hex.DecodeString(input.ImageSHA256); err != nil {
		return NewError(CodeScreenshotUnauthorized, "Image SHA-256 is invalid", false, err)
	}
	if input.MIME != "image/png" && input.MIME != "image/jpeg" {
		return NewError(CodeScreenshotUnauthorized, "Image MIME type is not allowed", false, nil)
	}
	if input.Width <= 0 || input.Height <= 0 || input.Width > 2048 || input.Height > 2048 || input.SizeBytes <= 0 || input.SizeBytes > 2*1024*1024 || input.SizeBytes != len(input.ImageBytes) {
		return NewError(CodeScreenshotUnauthorized, "Image dimensions or size exceed the request limit", false, nil)
	}
	return nil
}

func publicImageAuthorization(input ImageAuthorization) ImageAuthorization {
	result := input
	result.Images = append([]AuthorizedImage(nil), input.Images...)
	for index := range result.Images {
		result.Images[index].ImageBytes = nil
	}
	return result
}

func screenshotFromImage(image AuthorizedImage) ScreenshotAuthorization {
	return ScreenshotAuthorization{ImageSHA256: image.ImageSHA256, MIME: image.MIME, Width: image.Width, Height: image.Height, SizeBytes: image.SizeBytes, ImageBytes: image.ImageBytes}
}

func authorizedFromScreenshot(image ScreenshotAuthorization) AuthorizedImage {
	return AuthorizedImage{SourceKind: "page_screenshot", ReferenceID: image.SnapshotID, ImageSHA256: image.ImageSHA256, MIME: image.MIME, Width: image.Width, Height: image.Height, SizeBytes: image.SizeBytes, ImageBytes: image.ImageBytes}
}

func authorizedProviderImages(images []AuthorizedImage) []provider.ImageAttachment {
	result := make([]provider.ImageAttachment, len(images))
	for index, image := range images {
		result[index] = provider.ImageAttachment{MIME: image.MIME, Bytes: image.ImageBytes}
	}
	return result
}

func zeroAuthorizedImages(images []AuthorizedImage) {
	for index := range images {
		zeroBytes(images[index].ImageBytes)
		images[index].ImageBytes = nil
	}
}

func zeroBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}
