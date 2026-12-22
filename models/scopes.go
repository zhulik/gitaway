package models

import "go.laravel.com/model"

func whereNull[T any](column string) func(*model.Builder[T]) *model.Builder[T] {
	return func(q *model.Builder[T]) *model.Builder[T] {
		return q.WhereNull(column)
	}
}

func whereNotNull[T any](column string) func(*model.Builder[T]) *model.Builder[T] {
	return func(q *model.Builder[T]) *model.Builder[T] {
		return q.WhereNotNull(column)
	}
}

func whereEq[T any](column string, value any) func(*model.Builder[T]) *model.Builder[T] {
	return func(q *model.Builder[T]) *model.Builder[T] {
		return q.WhereEq(column, value)
	}
}
