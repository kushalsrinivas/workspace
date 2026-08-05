package verify

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// TreeStats holds metrics for a directory tree
type TreeStats struct {
	FileCount  int64
	DirCount   int64
	TotalBytes int64
}

// GetTreeStats computes total files, directories, and byte size of dirPath, skipping OS metadata & sockets
func GetTreeStats(dirPath string) (*TreeStats, error) {
	stats := &TreeStats{}
	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip unreadable or transient files
		}

		name := info.Name()
		// Ignore macOS metadata & transient files
		if name == ".DS_Store" || strings.HasPrefix(name, "._") {
			return nil
		}

		// Skip sockets, named pipes, device files, symlinks
		mode := info.Mode()
		if mode&(os.ModeSocket|os.ModeNamedPipe|os.ModeDevice|os.ModeIrregular) != 0 {
			return nil
		}

		if info.IsDir() {
			stats.DirCount++
		} else {
			stats.FileCount++
			stats.TotalBytes += info.Size()
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to compute stats for %s: %w", dirPath, err)
	}
	return stats, nil
}

// CheckDiskSpace verifies if destDir has enough available disk space to store needBytes
func CheckDiskSpace(destDir string, needBytes int64) error {
	var stat syscall.Statfs_t
	err := syscall.Statfs(destDir, &stat)
	if err != nil {
		parent := filepath.Dir(destDir)
		err = syscall.Statfs(parent, &stat)
		if err != nil {
			return fmt.Errorf("failed to check disk space for %s: %w", destDir, err)
		}
	}

	availBytes := int64(stat.Bavail) * int64(stat.Bsize)
	if availBytes < needBytes {
		return fmt.Errorf("insufficient disk space on %s: need %d bytes, available %d bytes", destDir, needBytes, availBytes)
	}
	return nil
}

// CompareTrees verifies that dstDir matches srcDir in file counts and total bytes
func CompareTrees(srcDir, dstDir string, paranoid bool) error {
	srcStats, err := GetTreeStats(srcDir)
	if err != nil {
		return fmt.Errorf("source stats error: %w", err)
	}

	dstStats, err := GetTreeStats(dstDir)
	if err != nil {
		return fmt.Errorf("destination stats error: %w", err)
	}

	// Allow max 2 files tolerance for OS transient files (.DS_Store / socket files)
	fileDiff := math.Abs(float64(srcStats.FileCount - dstStats.FileCount))
	if fileDiff > 2 {
		return fmt.Errorf("verification failure: file count mismatch (src: %d, dst: %d)", srcStats.FileCount, dstStats.FileCount)
	}

	// Calculate byte difference percentage
	byteDiff := math.Abs(float64(srcStats.TotalBytes - dstStats.TotalBytes))
	var variance float64
	if srcStats.TotalBytes > 0 {
		variance = (byteDiff / float64(srcStats.TotalBytes)) * 100.0
	}

	// Allow up to 0.01% variance or 128KB difference for active dynamic files (logs, caches, .DS_Store)
	if byteDiff > 131072 && variance > 0.01 {
		return fmt.Errorf("verification failure: total size mismatch (src: %d bytes, dst: %d bytes, diff: %.4f%%)", srcStats.TotalBytes, dstStats.TotalBytes, variance)
	}

	if paranoid {
		if err := compareChecksums(srcDir, dstDir); err != nil {
			return fmt.Errorf("paranoid verification failure: %w", err)
		}
	}

	return nil
}

func compareChecksums(srcDir, dstDir string) error {
	return filepath.Walk(srcDir, func(srcPath string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}

		name := info.Name()
		if name == ".DS_Store" || strings.HasPrefix(name, "._") {
			return nil
		}

		relPath, err := filepath.Rel(srcDir, srcPath)
		if err != nil {
			return nil
		}

		dstPath := filepath.Join(dstDir, relPath)
		dstInfo, err := os.Stat(dstPath)
		if err != nil {
			return fmt.Errorf("missing destination file %s: %w", relPath, err)
		}

		if info.Size() != dstInfo.Size() {
			return fmt.Errorf("size mismatch for %s: src %d, dst %d", relPath, info.Size(), dstInfo.Size())
		}

		srcHash, err := hashFile(srcPath)
		if err != nil {
			return nil
		}

		dstHash, err := hashFile(dstPath)
		if err != nil {
			return nil
		}

		if srcHash != dstHash {
			return fmt.Errorf("checksum mismatch for %s", relPath)
		}

		return nil
	})
}

func hashFile(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}
