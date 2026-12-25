// Package s3blob implements the blob driver for S3-compatible storage such as
// MinIO or Alibaba Cloud OSS, registered as "s3".
//
// Keys are used as object names unchanged, and signed URLs are S3 presigned
// GET requests (signature version 4). The bucket must already exist.
//
// A server may honor less than blob.ValidateKey allows: MinIO refuses a key
// with a "/"-separated segment longer than 255 bytes.
//
// An upload that fails is aborted. A process that dies during a large upload
// leaves an incomplete multipart upload behind, which only a lifecycle rule of
// the bucket (AbortIncompleteMultipartUpload) removes.
package s3blob
