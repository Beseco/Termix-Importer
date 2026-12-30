package hoststore

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"os"
)

func (c *Central) Backup(ctx context.Context, dst io.Writer) error {
	return c.do(ctx, "GET", "admin/backup", nil, dst)
}

// uploadBody is a file sent as it is, not as JSON. reader starts anew on each login retry.
type uploadBody interface {
	reader() io.Reader
	mime() string
	length() int64
}

func (b *restoreBody) mime() string  { return b.contentType }
func (b *restoreBody) length() int64 { return int64(len(b.prefix)+len(b.suffix)) + b.size }

// Rebuild the multipart stream on each login retry without buffering the database.
type restoreBody struct {
	prefix, suffix []byte
	contentType    string
	file           *os.File
	size           int64
}

func (b *restoreBody) reader() io.Reader {
	return io.MultiReader(bytes.NewReader(b.prefix), io.NewSectionReader(b.file, 0, b.size), bytes.NewReader(b.suffix))
}

func (c *Central) Restore(ctx context.Context, file *os.File) error {
	st, err := file.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > 1<<30 {
		return errors.New("Bitte eine gültige Sicherungsdatei bis 1 GB wählen")
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err = w.WriteField("bestaetigung", "WIEDERHERSTELLEN"); err != nil {
		return err
	}
	if _, err = w.CreateFormFile("datei", "sicherung.sqlite"); err != nil {
		return err
	}
	split := buf.Len()
	if err = w.Close(); err != nil {
		return err
	}
	body := &restoreBody{buf.Bytes()[:split], buf.Bytes()[split:], w.FormDataContentType(), file, st.Size()}
	var result struct{ OK bool }
	if err = c.do(ctx, "POST", "admin/restore", body, &result); err != nil {
		return err
	}
	if !result.OK {
		return errors.New("Die Zentrale hat die Wiederherstellung nicht bestätigt")
	}
	return nil
}
