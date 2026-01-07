package main

// REFACTOR NOTES:
// Copied from ./base/storage/s3 to allow us to update the S3 struct to have exported fields.
// This was done to allow work in the package main as an intermediate step extracting
// application functionality.

import (
	"bytes"
	"net/url"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/aws/aws-sdk-go/service/s3/s3manager"
	"github.com/openela/mothership/base/awsutils"
	"github.com/openela/mothership/base/storage"
)

// S3 is an implementation of the Storage interface for S3.
type S3 struct {
	storage.Storage

	Bucket     string
	Uploader   *s3manager.Uploader
	Downloader *s3manager.Downloader
}

// New creates a new S3 storage backend.
// Supports AWS CLI related environment variables.
func New(bucket string) (*S3, error) {
	awsCfg := &aws.Config{}
	awsutils.FillOutConfig(awsCfg)

	sess, err := session.NewSession(awsCfg)
	if err != nil {
		return nil, err
	}

	uploader := s3manager.NewUploader(sess)
	downloader := s3manager.NewDownloader(sess)

	return &S3{
		Bucket:     bucket,
		Uploader:   uploader,
		Downloader: downloader,
	}, nil
}

// Download downloads a file from the storage backend to the given path.
func (s *S3) Download(object string, toPath string) error {
	f, err := os.OpenFile(toPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = s.Downloader.Download(f, &s3.GetObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(object),
	})
	if err != nil {
		if awsErr, ok := err.(awserr.Error); ok {
			if awsErr.Code() == s3.ErrCodeNoSuchKey {
				return storage.ErrNotFound
			}
		}
	}

	return err
}

// Get returns the contents of a file from the storage backend.
func (s *S3) Get(object string) ([]byte, error) {
	buf := aws.NewWriteAtBuffer([]byte{})

	_, err := s.Downloader.Download(buf, &s3.GetObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(object),
	})
	if err != nil {
		if awsErr, ok := err.(awserr.Error); ok {
			if awsErr.Code() == s3.ErrCodeNoSuchKey {
				return nil, storage.ErrNotFound
			}
		}
	}

	return buf.Bytes(), err
}

// Put uploads a file to the storage backend.
func (s *S3) Put(object string, fromPath string) (*storage.UploadInfo, error) {
	f, err := os.Open(fromPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	result, err := s.Uploader.Upload(&s3manager.UploadInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(object),
		Body:   f,
	})

	return &storage.UploadInfo{
		Location:  result.Location,
		VersionID: result.VersionID,
	}, err
}

// PutBytes uploads a file to the storage backend.
func (s *S3) PutBytes(object string, data []byte) (*storage.UploadInfo, error) {
	result, err := s.Uploader.Upload(&s3manager.UploadInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(object),
		Body:   aws.ReadSeekCloser(bytes.NewBuffer(data)),
	})

	return &storage.UploadInfo{
		Location:  result.Location,
		VersionID: result.VersionID,
	}, err
}

// Delete deletes a file from the storage backend.
func (s *S3) Delete(object string) error {
	_, err := s.Uploader.S3.DeleteObject(&s3.DeleteObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(object),
	})
	if err != nil {
		if awsErr, ok := err.(awserr.Error); ok {
			if awsErr.Code() == s3.ErrCodeNoSuchKey {
				return storage.ErrNotFound
			}
		}
	}
	return err
}

// Exists checks if a file exists in the storage backend.
func (s *S3) Exists(object string) (bool, error) {
	_, err := s.Uploader.S3.HeadObject(&s3.HeadObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(object),
	})
	if err != nil {
		if awsErr, ok := err.(awserr.Error); ok {
			if awsErr.Code() == s3.ErrCodeNoSuchKey {
				return false, nil
			}
		}
		if strings.Contains(err.Error(), "NotFound") {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// CanReadURI checks if a URI can be read by the storage backend.
func (s *S3) CanReadURI(uri string) (bool, error) {
	parsed, err := url.Parse(uri)
	if err != nil {
		return false, err
	}

	if parsed.Scheme != "s3" {
		return false, nil
	}

	// Verify that the host matches the bucket.
	if parsed.Host != s.Bucket {
		return false, nil
	}

	return true, nil
}

// REFACTOR NOTES:
// New Code created to handle config via dependency injection and not magical env var setting.

func CreateStorage(cfg S3Config) (*S3, error) {
	awsCfg := CreateAWSConfig(cfg)
	sess, err := session.NewSession(awsCfg)
	if err != nil {
		return nil, err
	}

	uploader := s3manager.NewUploader(sess)
	downloader := s3manager.NewDownloader(sess)

	return &S3{
		Bucket:     cfg.Bucket,
		Uploader:   uploader,
		Downloader: downloader,
	}, nil
}

// CreateAWSConfig is a refactored and simplified version of awsutils.FillOutConfig
// that doesn't rely on env vars outside of the main package.
func CreateAWSConfig(cfg S3Config) *aws.Config {
	creds := credentials.NewStaticCredentials(cfg.AccessKey, cfg.SecretKey, "")
	awsCfg := &aws.Config{
		Region:     &cfg.Region,
		Endpoint:   aws.String(cfg.Endpoint),
		DisableSSL: aws.Bool(false),
	}

	return awsCfg.WithCredentials(creds)
}
