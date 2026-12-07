package repository

import (
	"context"
	"database/sql"
	"fmt"
	"gosplitbill/model"

	"github.com/google/uuid"
)

type PostgraseBillsRepository struct {
	db *sql.DB
}


func NewPostgraseBillsRepository(db *sql.DB) *PostgraseBillsRepository {
	return &PostgraseBillsRepository{db: db}
}

func(r *PostgraseBillsRepository) CreateBill(ctx context.Context, bill *model.Bill) error {
	query := `INSERT INTO bills (user_id, title, tax_amount, service_amount, discount_amount, receipt_total,receipt_image_path, ocr_raw_text, status, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now(), now()) RETURNING id, created_at`

	err := r.db.QueryRowContext(ctx, query, bill.UserID, bill.Title, bill.TaxAmount, bill.ServiceAmount, bill.DiscountAmount, bill.ReceiptTotal, bill.ReceiptImagePath, bill.OcrRawText, bill.Status).Scan(&bill.ID, &bill.CreatedAt)
	if err != nil {
		return fmt.Errorf("gagal membuat bill: %w", err)
	}

	return nil
}


func(r *PostgraseBillsRepository) DeleteBills(ctx context.Context, billID uuid.UUID) error {
	query := `
		WITH delete_bill_items AS (
			DELETE FROM bill_items
			WHERE bill_id = $1
			RETURNING id
		),
		delete_participants AS (
			DELETE FROM participants
			WHERE bill_id = $2
			RETURNING id
		),
		delete_assigment AS (
			DELETE FROM item_assignments
			WHERE item_id IN (SELECT id FROM delete_bill_items)
				OR participant_id IN(SELECT id FROM delete_participants)
		)
		DELETE FROM bills
		WHERE id = $3
	`

	result, err := r.db.ExecContext(ctx, query, billID, billID, billID)
	if err != nil {
		return fmt.Errorf("gagal menghapus bill: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("gagal membuat rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("transaction tidak ditemukan atau bukan milik user ini")
	}

	return nil
}

// func(r *PostgraseBillsRepository) BillInformation(ctx context.Context, userID, billID uuid.UUID) 