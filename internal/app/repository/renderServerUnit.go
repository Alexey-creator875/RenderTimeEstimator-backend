package repository

import (
	"RenderTimeEstimator/internal/app/ds"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/minio/minio-go/v7"
	"gorm.io/gorm"
)

func extensionFor(contentType string) string {
	switch contentType {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/quicktime":
		return ".mov"
	case "video/x-msvideo":
		return ".avi"
	case "video/x-matroska":
		return ".mkv"
	}
	return ""
}

func (r *Repository) GetPublishedRenderServerUnit(id int) (ds.RenderServerUnit, error) {
	renderServerUnit := ds.RenderServerUnit{}
	err := r.db.Where("id = ? AND status = ?", id, "published").First(&renderServerUnit).Error

	if err != nil {
		return ds.RenderServerUnit{}, err
	}

	return renderServerUnit, nil
}
func (r *Repository) GetPublishedRenderServerUnits(
    minRam, maxRam *int,
    limit, offset int,
) ([]ds.RenderServerUnit, int64, error) {

    var renderServerUnits []ds.RenderServerUnit
    var total int64

    query := r.db.Model(&ds.RenderServerUnit{}).
        Where("status = ?", "published")

    if minRam != nil && maxRam != nil {
        query = query.Where("ram BETWEEN ? AND ?", *minRam, *maxRam)
    }

    err := query.Count(&total).Error

    if err != nil {
        return nil, 0, err
    }

    err = query.
        Order("id ASC").
        Offset(offset).
        Limit(limit).
        Find(&renderServerUnits).
        Error

    if err != nil {
        return nil, 0, err
    }

    return renderServerUnits, total, nil
}

func (r *Repository) GetDraftRenderServerUnit(creatorID uint) (*ds.RenderServerUnit, error) {
	draftRenderServerUnit := ds.RenderServerUnit{}
	err := r.db.Where("status = ? AND creator_id = ?", "draft", creatorID).Take(&draftRenderServerUnit).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}

		return &ds.RenderServerUnit{}, err
	}

	return &draftRenderServerUnit, nil
}

func (r *Repository) GetPublishedRenderServerUnitNextTo(id int) (ds.RenderServerUnit, error) {
	var next ds.RenderServerUnit
	err := r.db.Where("id > ?", id).Order("id ASC").First(&next).Error

	if err != nil {
		return ds.RenderServerUnit{}, err
	}

	return next, nil
}

func (r *Repository) AddDraftRenderServerUnit(renderServerUnit *ds.RenderServerUnit) error {
	err := r.db.Create(renderServerUnit).Error

	if err != nil {
		return err
	}

	return nil
}

func (r *Repository) UpdateRenderServerUnit(renderServerUnit ds.RenderServerUnit) error {
	err := r.db.Save(&renderServerUnit).Error

	if err != nil {
		return err
	}

	return nil
}

func (r *Repository) DeleteRenderServerUnit(id int) error {
	query := "UPDATE render_server_units SET status = $1 WHERE id = $2"

    err := r.db.Exec(query, "deleted", id).Error

    if err != nil {
        return err
    }

    return nil
}


func (r *Repository) AddOrReplaceRenderServerUnitImage(RenderServerUnitID uint, header *multipart.FileHeader, ctx context.Context) error {
	file, err := header.Open()
	if err != nil {
		return fmt.Errorf("ошибка открытия файла: %w", err)
	}

	defer file.Close()

	buffer := make([]byte, 512)
	_, err = file.Read(buffer)

	if err != nil {
		return fmt.Errorf("ошибка чтения файла: %w", err)
	}

	contentType := http.DetectContentType(buffer)
	filename := strconv.FormatUint(uint64(RenderServerUnitID), 10) + "_image" + extensionFor(contentType)

	_, err = file.Seek(0, 0)
	if err != nil {
		return fmt.Errorf("ошибка перемещения по файловому потоку: %w", err)
	}

	_, err = r.minio.PutObject(
		ctx,
		r.minio_bucket_name,
		filename,
		file,
		header.Size,
		minio.PutObjectOptions{
			ContentType: contentType,
		})

	if err != nil {
		return fmt.Errorf("не удалось добавить объект в хранилище minio: %w", err)
	}

	err = r.db.Model(&ds.RenderServerUnit{}).Where("id = ?", RenderServerUnitID).UpdateColumn("Image", "http://127.0.0.1:9000/"+r.minio_bucket_name+"/"+filename).Error
	if err != nil {
		r.minio.RemoveObject(
			ctx,
			r.minio_bucket_name,
			filename,
			minio.RemoveObjectOptions{})

		return fmt.Errorf("ошибка сохранения пути к изображению: %w", err)
	}

	return nil
}

func (r *Repository) AddOrReplaceRenderServerUnitVideo(RenderServerUnitID uint, header *multipart.FileHeader, ctx context.Context) error {
	file, err := header.Open()
	if err != nil {
		return fmt.Errorf("ошибка открытия файла: %w", err)
	}
	defer file.Close()

	buffer := make([]byte, 512)
	_, err = file.Read(buffer)
	if err != nil {
		return fmt.Errorf("ошибка чтения файла: %w", err)
	}

	contentType := http.DetectContentType(buffer)

	filename := strconv.FormatUint(uint64(RenderServerUnitID), 10) + "_video" + extensionFor(contentType)

	if _, err := file.Seek(0, 0); err != nil {
		return fmt.Errorf("ошибка перемещения по файловому потоку: %w", err)
	}

	if _, err := r.minio.PutObject(
		ctx,
		r.minio_bucket_name,
		filename,
		file,
		header.Size,
		minio.PutObjectOptions{ContentType: contentType},
	); err != nil {
		return fmt.Errorf("не удалось добавить объект в хранилище minio: %w", err)
	}

	url := "http://127.0.0.1:9000/" + r.minio_bucket_name + "/" + filename
	err = r.db.Model(&ds.RenderServerUnit{}).
		Where("id = ?", RenderServerUnitID).
		UpdateColumn("video", url).Error
	if err != nil {
		r.minio.RemoveObject(ctx, r.minio_bucket_name, filename, minio.RemoveObjectOptions{})
		return fmt.Errorf("ошибка сохранения пути к видео: %w", err)
	}

	return nil
}
