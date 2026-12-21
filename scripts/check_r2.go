package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func main() {
	// R2 Configuration (set R2_ENDPOINT, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY, R2_BUCKET in your env)
	endpoint := os.Getenv("R2_ENDPOINT")
	accessKeyID := os.Getenv("R2_ACCESS_KEY_ID")
	secretAccessKey := os.Getenv("R2_SECRET_ACCESS_KEY")
	bucket := os.Getenv("R2_BUCKET")
	prefix := "videos/"

	if endpoint == "" || accessKeyID == "" || secretAccessKey == "" || bucket == "" {
		log.Fatal("set R2_ENDPOINT, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY, R2_BUCKET")
	}

	// Create AWS config for R2
	cfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithRegion("auto"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			accessKeyID,
			secretAccessKey,
			"",
		)),
	)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Create S3 client with R2 endpoint
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})

	// List objects in the bucket
	fmt.Printf("Checking R2 bucket: %s\n", bucket)
	fmt.Printf("Prefix: %s\n\n", prefix)

	input := &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	}

	result, err := client.ListObjectsV2(context.TODO(), input)
	if err != nil {
		log.Fatalf("Failed to list objects: %v", err)
	}

	if len(result.Contents) == 0 {
		fmt.Println("❌ No files found in R2 bucket")
		fmt.Println("\nNote: The InitiateUpload tests only generate presigned URLs.")
		fmt.Println("They don't actually upload files to R2.")
		fmt.Println("To test actual uploads, you need to:")
		fmt.Println("  1. Get the presigned URL from InitiateUpload")
		fmt.Println("  2. Use that URL to PUT the actual file data to R2")
		fmt.Println("  3. Call ConfirmUpload to mark the upload as complete")
	} else {
		fmt.Printf("✅ Found %d file(s) in R2 bucket:\n\n", len(result.Contents))
		for i, obj := range result.Contents {
			fmt.Printf("%d. Key: %s\n", i+1, *obj.Key)
			fmt.Printf("   Size: %d bytes\n", obj.Size)
			fmt.Printf("   Last Modified: %v\n\n", *obj.LastModified)
		}
	}

	// Check for specific test video IDs
	fmt.Println("Checking for test video IDs:")
	testVideoIDs := []string{
		"797b1ead-0a4a-41d2-94e0-5edfa15abe2e", // Latest E2E test
		"faaf365d-c18b-44c1-a9a9-84112e7a3c5d", // Previous E2E test
		"9300f815-a118-44b2-9095-0d26366793ab", // Earlier test
		"53867ddd-7bf2-4add-8e88-506d9e3c602a",
		"7f5ce3e5-2ee3-43d3-8dd2-54d452293e3e",
	}

	for _, videoID := range testVideoIDs {
		expectedKey := prefix + videoID + "/source/fashion_360_video.mp4"
		found := false
		for _, obj := range result.Contents {
			if *obj.Key == expectedKey {
				found = true
				break
			}
		}
		if found {
			fmt.Printf("✅ %s - FOUND\n", videoID)
		} else {
			fmt.Printf("❌ %s - NOT FOUND\n", videoID)
		}
	}
}
