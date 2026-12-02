package viya

import (
	"context"
	"iter"
	"net/http"
)

// ListAll iterates over a SAS Viya collection, following paging until the
// collection is exhausted.
//
// path is the collection endpoint, for example "/batch/jobs". T is the item
// type, so callers name it explicitly:
//
//	for job, err := range ListAll[BatchJob](ctx, client, "/batch/jobs", ListOptions{Limit: 100}) {
//		...
//	}
func ListAll[T any](ctx context.Context, c *Client, path string, opts ListOptions) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		paging := opts
		for {
			if err := ctx.Err(); err != nil {
				var zero T
				yield(zero, err)
				return
			}

			var page ListResponse[T]
			_, err := c.do(ctx, "ListAll", apiCall{
				method: http.MethodGet,
				path:   path,
				accept: AcceptCollection,
				query:  listQuery(paging),
				result: &page,
			})
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}

			for _, item := range page.Items {
				if !yield(item, nil) {
					return
				}
			}

			if len(page.Items) == 0 {
				return
			}
			next := paging.Start + len(page.Items)
			if page.Count > 0 && next >= page.Count {
				return
			}

			// The server may cap the requested limit. Use its effective page
			// size so a short page is not mistaken for the end of the
			// collection when count reports more items.
			pageSize := page.Limit
			if pageSize <= 0 {
				pageSize = paging.Limit
			}
			if pageSize <= 0 {
				pageSize = len(page.Items)
			}
			if len(page.Items) < pageSize {
				return
			}
			paging.Start = next
			paging.Limit = pageSize
		}
	}
}
