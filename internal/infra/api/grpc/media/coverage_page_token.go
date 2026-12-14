package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"time"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

const (
	coveragePageTokenVersion = 1
	coverageCursorSize       = 1 + 3*8
	maxCoveragePageTokenSize = 256
)

var errInvalidCoveragePageToken = errors.New("invalid coverage page token")

func encodeCoveragePageToken(cursor ports.CoverageCursor, f ports.CoverageFilter) string {
	data := make([]byte, 1, coverageCursorSize+sha256.Size)
	data[0] = coveragePageTokenVersion
	data = binary.BigEndian.AppendUint64(data, uint64(cursor.Start.Unix()))
	data = binary.BigEndian.AppendUint64(data, cursor.ScheduleID)
	data = binary.BigEndian.AppendUint64(data, cursor.HistoryID)
	digest := coveragePageTokenDigest(data, f)
	return base64.RawURLEncoding.EncodeToString(append(data, digest[:]...))
}

func decodeCoveragePageToken(token string, f ports.CoverageFilter) (*ports.CoverageCursor, error) {
	if token == "" {
		return nil, nil
	}
	encoding := base64.RawURLEncoding.Strict()
	if f.PageSize == 0 || len(token) > maxCoveragePageTokenSize ||
		len(token) != encoding.EncodedLen(coverageCursorSize+sha256.Size) {
		return nil, errInvalidCoveragePageToken
	}
	data, err := encoding.DecodeString(token)
	if err != nil || len(data) != coverageCursorSize+sha256.Size || data[0] != coveragePageTokenVersion {
		return nil, errInvalidCoveragePageToken
	}
	digest := coveragePageTokenDigest(data[:coverageCursorSize], f)
	if !bytes.Equal(digest[:], data[coverageCursorSize:]) {
		return nil, errInvalidCoveragePageToken
	}
	return &ports.CoverageCursor{
		Start:      time.Unix(int64(binary.BigEndian.Uint64(data[1:])), 0).UTC(),
		ScheduleID: binary.BigEndian.Uint64(data[9:]),
		HistoryID:  binary.BigEndian.Uint64(data[17:]),
	}, nil
}

// Bind the cursor to the resolved query. Authorization remains in the scope check and SQL filters.
func coveragePageTokenDigest(cursor []byte, f ports.CoverageFilter) [sha256.Size]byte {
	data := make([]byte, 0, coverageCursorSize+5*8+2*4)
	data = append(data, cursor...)
	data = binary.BigEndian.AppendUint64(data, uint64(f.From.Unix()))
	data = binary.BigEndian.AppendUint32(data, uint32(f.From.Nanosecond()))
	data = binary.BigEndian.AppendUint64(data, uint64(f.To.Unix()))
	data = binary.BigEndian.AppendUint32(data, uint32(f.To.Nanosecond()))
	data = binary.BigEndian.AppendUint64(data, f.CondominiumID)
	data = binary.BigEndian.AppendUint64(data, f.DvrID)
	data = binary.BigEndian.AppendUint64(data, f.CameraID)
	return sha256.Sum256(data)
}
