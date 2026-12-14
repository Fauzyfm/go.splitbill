package repository

import (
	"context"
	"database/sql"
	"fmt"
	"gosplitbill/model"

	"github.com/google/uuid"
)

type BillRepository interface {
	CreateBill(ctx context.Context, bill *model.Bill) error
	DeleteBills(ctx context.Context, billID uuid.UUID) error
	BillInformation(ctx context.Context, userID, billID uuid.UUID) ([]model.BillInformations, error)
	UpdateBill(ctx context.Context, userID, billID uuid.UUID, billUpdate model.BillAfterValidasi) (retErr error)
	GetAllBills(ctx context.Context, userID uuid.UUID) ([]model.Bill, error)
}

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

func(r *PostgraseBillsRepository) BillInformation(ctx context.Context, userID, billID uuid.UUID) ([]model.BillInformations, error) {
	query := `
	WITH item_weight AS (
		SELECT ia.item_id, SUM(ia.weight) as total_weight
		FROM item_assignments ia
		JOIN bill_items bi ON bi.id = ia.item_id
		WHERE bi.bill_id = $1
		GROUP BY ia.item_id
	),
	detail AS (
		SELECT
        u.name  AS user_name,
        b.id    AS bill_id,
        b.tax_amount,
        b.service_amount,
        b.discount_amount,
        b.status,
        bi.name AS item_name,
        bi.qty,
        bi.unit_price,
        bi.qty * bi.unit_price AS total_unit,
        p.id    AS participant_id,
        p.name  AS participant_name,
        ia.weight,
        (bi.qty * bi.unit_price * ia.weight / iw.total_weight) AS subtotal,
        b.created_at 
		FROM users u
		INNER JOIN bills b             ON u.id = b.user_id
		INNER JOIN bill_items bi       ON b.id = bi.bill_id
		INNER JOIN participants p      ON b.id = p.bill_id
		INNER JOIN item_assignments ia ON bi.id = ia.item_id AND p.id = ia.participant_id
		INNER JOIN item_weight iw      ON iw.item_id = bi.id
		WHERE u.id = $2
		AND b.id = $3
	),
	per_participant AS (    
		SELECT
			participant_id,
			participant_name,
			MAX(tax_amount + service_amount - discount_amount) AS extra,
			SUM(subtotal) AS subtotal
		FROM detail
		GROUP BY participant_id, participant_name
	),
	allocated AS (
		SELECT
			pp.*,
			(pp.extra * pp.subtotal / SUM(pp.subtotal) OVER ()) AS base_share,
			ROW_NUMBER() OVER (ORDER BY pp.participant_id DESC) AS rn_last
		FROM per_participant pp
	),
	final AS (
	    SELECT
        participant_id,
        participant_name,
        subtotal,
        base_share
          + CASE WHEN rn_last = 1
                 THEN extra - SUM(base_share) OVER ()
                 ELSE 0 END AS tax_service_share,
        subtotal + base_share
          + CASE WHEN rn_last = 1
                 THEN extra - SUM(base_share) OVER ()
                 ELSE 0 END AS total_due
  	  FROM allocated
	)
	SELECT
		f.participant_name,
		d.item_name,
		d.qty,
		d.unit_price,
		d.total_unit,
		d.weight,
		ROUND(d.subtotal, 2)          AS item_amount_due,
		ROUND(f.subtotal, 2)          AS participant_subtotal,
		ROUND(f.tax_service_share, 0) AS tax_service_share,
		ROUND(f.total_due, 0)         AS total_due,
		d.created_at 
	FROM final f
	JOIN detail d ON d.participant_id = f.participant_id
	ORDER BY f.participant_name, d.item_name;
	`


	rows, err := r.db.QueryContext(ctx, query, billID, userID, billID)
	if err != nil {
		return []model.BillInformations{}, fmt.Errorf("gagal mengambil data :%w", err)
	}

	defer rows.Close()

	var BillInfo []model.BillInformations
	for rows.Next() {
		var data model.BillInformations
		if err := rows.Scan(&data.ParticipantName, &data.ItemName, &data.Qty, &data.UnitPrice, &data.TotalUnit, &data.Weight, &data.ItemAmountDue, &data.ParticipantSubtotal, &data.TaxServiceShare, &data.TotalDue, &data.CreatedAt); err != nil {
			return []model.BillInformations{}, fmt.Errorf("gagal membaca data bill information: %w", err)
		}

		BillInfo = append(BillInfo, data)
	}

	if err := rows.Err(); err != nil {
		return []model.BillInformations{}, fmt.Errorf("error saat iterasi data bills: %w", err)
	}

	return BillInfo, nil

}

func(r *PostgraseBillsRepository) UpdateBill(ctx context.Context, userID, billID uuid.UUID, billUpdate model.BillAfterValidasi) (retErr error) {
	for _, assignment := range billUpdate.Assignments {
		if assignment.ItemIndex < 0 || assignment.ItemIndex >= len(billUpdate.Items) {
			return fmt.Errorf("item index tidak valid")
		}
		if assignment.ParticipantIndex < 0 || assignment.ParticipantIndex >= len(billUpdate.Participants) {
			return fmt.Errorf("participant index tidak valid")
		}
		if assignment.Weight <= 0 {
			return fmt.Errorf("Weight harus lebih besar dari 0")
		}
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai update transaksi bill: %w", err)
	}

	defer func() {
		if retErr != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil && rollbackErr != sql.ErrTxDone {
				retErr = fmt.Errorf("%w (rollback gagal: %v)", retErr, rollbackErr)
			}
		}
	}()

	const updateBillQuery = `
		UPDATE bills
		SET title = $3,
			tax_amount = $4,
			service_amount = $5,
			discount_amount = $6,
			receipt_total = $7,
			receipt_image_path = $8,
			ocr_raw_text = $9
		WHERE id = $1 AND user_id = $2
		RETURNING id
	`

	var updateBillID uuid.UUID
	err = tx.QueryRowContext(
		ctx,
		updateBillQuery,
		billID,
		userID,
		billUpdate.Bill.Title,
		billUpdate.Bill.TaxAmount,
		billUpdate.Bill.ServiceAmount,
		billUpdate.Bill.DiscountAmount,
		billUpdate.Bill.ReceiptTotal,
		billUpdate.Bill.ReceiptImagePath,
		billUpdate.Bill.OcrRawText,
	).Scan(&updateBillID)
	if err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("bill tidak ditemukan atau tidak memiliki akses")
		}
		return fmt.Errorf("gagal memperbarui bill: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM bill_items WHERE bill_id = $1`, billID); err != nil {
		return fmt.Errorf("gagal menghapus item lama: %w", err)
	}
    if _, err := tx.ExecContext(ctx, `DELETE FROM participants WHERE bill_id = $1`, billID); err != nil {
        return fmt.Errorf("gagal menghapus participant lama: %w", err)
    }

	itemIDs := make([]uuid.UUID, len(billUpdate.Items))
	const insertItemQuery = `
		INSERT INTO bill_items (bill_id, name, qty, unit_price)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`

	for i, item := range billUpdate.Items {
		if err := tx.QueryRowContext(
			ctx,
			insertItemQuery,
			billID,
			item.NameItem,
			item.Qty,
			item.ItemPrice,
		).Scan(&itemIDs[i]); err != nil {
			return fmt.Errorf("gagal menyimpan item: %w", err)
		} 
	}

	    participantIDs := make([]uuid.UUID, len(billUpdate.Participants))
    const insertParticipantQuery = `
        INSERT INTO participants (bill_id, name)
        VALUES ($1, $2)
        RETURNING id
    `
    for i, participant := range billUpdate.Participants {
        if err := tx.QueryRowContext(
            ctx,
            insertParticipantQuery,
            billID,
            participant.Name,
        ).Scan(&participantIDs[i]); err != nil {
            return fmt.Errorf("gagal menyimpan participant: %w", err)
        }
    }

    const insertAssignmentQuery = `
        INSERT INTO item_assignments (item_id, participant_id, weight)
        VALUES ($1, $2, $3)
    `
    for _, assignment := range billUpdate.Assignments {
        if _, err := tx.ExecContext(
            ctx,
            insertAssignmentQuery,
            itemIDs[assignment.ItemIndex],
            participantIDs[assignment.ParticipantIndex],
            assignment.Weight,
        ); err != nil {
            return fmt.Errorf("gagal menyimpan assignment: %w", err)
        }
    }

    if err := tx.Commit(); err != nil {
        return fmt.Errorf("gagal menyelesaikan transaksi update bill: %w", err)
    }

    return nil

}

func(r *PostgraseBillsRepository) GetAllBills(ctx context.Context, userID uuid.UUID) ([]model.Bill, error) {
	query := `
		SELECT id, title, tax_amount, service_amount, discount_amount, receipt_total, receipt_image_path , ocr_raw_text, status, created_at, updated_at  
		FROM bills
		WHERE user_id = $1
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return []model.Bill{},fmt.Errorf("gagal mengambil data: %w", err)
	}

	defer rows.Close()


	var bills []model.Bill
	for rows.Next() {
		var data model.Bill
		if err := rows.Scan(&data.ID, &data.Title, &data.TaxAmount, &data.ServiceAmount, &data.DiscountAmount, &data.ReceiptTotal, &data.ReceiptImagePath, &data.OcrRawText, &data.Status, &data.CreatedAt, &data.UpdateAt); err != nil {
			return []model.Bill{}, fmt.Errorf("gagal membaca data bill : %w", err)
		}

		bills = append(bills, data)
	}

	if err := rows.Err(); err != nil {
		return []model.Bill{}, fmt.Errorf("error saat iterasi data bill : %w", err)
	}

	return bills, nil

}