// Package localblob implements the local directory blob driver, registered as
// "local". It is meant for a single aiiotd process.
//
// Layout under the root directory:
//
//	objects/<xx>/<sha256 of the key, hex>   one file per object
//	tmp/                                    uploads in progress
//
// File names are derived from a hash of the key, so every valid key maps to a
// distinct file whatever its length, whether it is a prefix of another key, and
// whether or not the filesystem folds case or normalizes Unicode. Each file is
// the content followed by a JSON description, its length and a magic string:
// content and metadata are therefore replaced together by one rename.
//
// Signed URLs look like
//
//	<public URL>/blobs/<key, path-escaped>?expires=<unix seconds>&sig=<signature>
//
// where the signature is the unpadded base64url HMAC-SHA256, under
// Env.SigningKey, of "aiiot-blob-v1\n<expires>\n<key>".
package localblob
