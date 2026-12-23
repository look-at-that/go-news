package storage

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/look-at-that/go-news/domain"
	"go.etcd.io/bbolt"
)

const articlesBucketName = "articles"

var _ domain.Storage = (*BoltStore)(nil)

type BoltStore struct {
	db *bbolt.DB
}

func NewBoltStore(dbPath string, readOnly bool) (*BoltStore, error) {
	db, err := bbolt.Open(dbPath, 0600, &bbolt.Options{
		Timeout:  1 * time.Second,
		ReadOnly: readOnly,
	})

	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if !readOnly {
		err := db.Update(func(tx *bbolt.Tx) error {
			_, err = tx.CreateBucketIfNotExists([]byte(articlesBucketName))
			return err
		})

		if err != nil {
			db.Close()
			return nil, fmt.Errorf("failed to create bucket: %w", err)
		}
	}

	return &BoltStore{db: db}, nil
}

func (b *BoltStore) GetRecent(n int) []*domain.Article {
	var articles []*domain.Article

	b.db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(articlesBucketName))
		bucket.ForEach(func(k, v []byte) error {
			article := &domain.Article{}
			if err := json.Unmarshal(v, article); err != nil {
				return fmt.Errorf("Error unmarshalling article %s: %w", string(k), err)
			}
			articles = append(articles, article)
			return nil
		})
		return nil
	})

	slices.SortFunc(articles, func(a, b *domain.Article) int {
		if a.Published == nil && b.Published == nil {
			return 0
		}
		if a.Published == nil {
			return 1
		}
		if b.Published == nil {
			return -1
		}

		return a.Published.Compare(*b.Published)

	})

	if n > len(articles) {
		return articles
	}

	return articles[:n]
}

func (b *BoltStore) GetByID(ID string) (*domain.Article, error) {
	var foundArticle *domain.Article
	err := b.db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(articlesBucketName))

		articleData := bucket.Get([]byte(ID))

		if articleData == nil {
			return nil
		}

		foundArticle = &domain.Article{}

		if err := json.Unmarshal(articleData, foundArticle); err != nil {
			return fmt.Errorf("Error unmarshaling article %s: %w", ID, err)
		}

		return nil
	})

	return foundArticle, err
}

func (b *BoltStore) AddArticles(articles []*domain.Article) error {
	return b.db.Update(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(articlesBucketName))
		for _, article := range articles {
			data, err := json.Marshal(article)

			if err != nil {
				return fmt.Errorf("Failed to marshal article %s: %w", article.ID, err)
			}

			if err := bucket.Put([]byte(article.ID), data); err != nil {
				return fmt.Errorf("Failed to add article %s to bucket: %w", article.ID, err)
			}
		}

		return nil
	})
}

func (b *BoltStore) Close() error {
	return b.db.Close()
}
