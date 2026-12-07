package adminclient

import "fmt"

// PageRequest 使用 MyBatis offset 和页面大小，不使用页码。
type PageRequest struct {
	Start  int `json:"start"`
	Length int `json:"length"`
}

// Page 是 XXL-JOB Admin DataTables 风格分页响应。
type Page[T any] struct {
	RecordsTotal    int `json:"recordsTotal"`
	RecordsFiltered int `json:"recordsFiltered"`
	Data            []T `json:"data"`
}

func validatePage(page PageRequest, maxPageSize int) error {
	if page.Start < 0 {
		return fmt.Errorf("%w: Start must be >= 0", ErrInvalidArgument)
	}
	if page.Length <= 0 {
		return fmt.Errorf("%w: Length must be > 0", ErrInvalidArgument)
	}
	if page.Length > maxPageSize {
		return fmt.Errorf(
			"%w: Length %d exceeds MaxPageSize %d",
			ErrInvalidArgument,
			page.Length,
			maxPageSize,
		)
	}
	return nil
}
