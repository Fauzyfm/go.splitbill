package handler

import (
	"gosplitbill/model"
	"gosplitbill/service"

	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)



type BillsHandler struct {
	billService *service.BillService
}

func NewBillsHandler(billService *service.BillService) *BillsHandler {
	return &BillsHandler{billService: billService}
}

func (h *BillsHandler) SendImageForOcr(c *fiber.Ctx) error {
	userid := GetUserID(c)
	image, err := c.FormFile("file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "File gambar wajib diunggah pada field file",
		})
	}
	if image.Size > service.MaxOCRUploadSize {
		return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
			"success": false,
			"message": "Ukuran gambar maksimal 10 MB",
		})
	}

	parsed, err := h.billService.ScanReceipt(c.UserContext(), image, userid)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{
			"success": false,
			"message": err.Error(),
		})
	}

	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    parsed,
	})
}


func (h *BillsHandler) SaveBill(c *fiber.Ctx) error {
	var input model.BillAfterValidasi

	if err := c.BodyParser(&input); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": "Format Request tidak valid",
		})
	}

	input.Bill.UserID = GetUserID(c)
	input.Bill.Title = strings.TrimSpace(input.Bill.Title)

	if input.Bill.Title == "" {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": "Title wajib diisi",
		})
	}

	if len(input.Participants) == 0 {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": "Minimal harus ada 1 participant",
		})
	}

	result, err := h.billService.CreateBillAfterValidasi(c.Context(), &input)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": err.Error(),
		})
	}

	return c.Status(200).JSON(fiber.Map{
        "success": true,
        "data":    result,
    })
}

func (h *BillsHandler) DeleteBill(c *fiber.Ctx) error {
	BillID := c.Params("bill_id")
	userID := GetUserID(c)


	parseBillID, err := uuid.Parse(BillID)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": "gagal parse bill id",
		})
	}
	if err := h.billService.DeleteBill(c.Context(), parseBillID, userID); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": err.Error(),
		})
	}

	return c.Status(200).JSON(fiber.Map{
		"success": true,
		"message": "Bill berhasil dihapus",
	})

}

func (h *BillsHandler) GetBillInformations(c *fiber.Ctx) error {
	BillID := c.Params("bill_id")
	userID := GetUserID(c)

	parseBillID, err := uuid.Parse(BillID)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": "gagal parse bill id",
		})
	}

	data, err := h.billService.GetBillInformations(c.Context(), parseBillID, userID)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": err.Error(),
		})
	}
	return c.Status(200).JSON(fiber.Map{
		"success": true,
		"data": data,
	})

}


// endpoint put : /api/v1/bill/:bill_id
func (h *BillsHandler) UpdateBill(c *fiber.Ctx) error {
	billID := c.Params("bill_id")
	userID := GetUserID(c)

	parseBillID, err := uuid.Parse(billID)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": "gagal parse bill id",
		})
	}


	var input model.BillAfterValidasi
	if err := c.BodyParser(&input); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": "Format tidak sesuai",
		})
	}

	if err := h.billService.UpdateBill(c.Context(), parseBillID, userID, input); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": err.Error(),
		})
	}

	return c.Status(200).JSON(fiber.Map{
		"success": true,
		"message": "data berhasil di Upadate",
	})
}


// enpoint get : /api/v1/bill
func (h *BillsHandler) GetAllBills(c *fiber.Ctx) error {
	userID := GetUserID(c)

	bills, err := h.billService.GetAllBills(c.Context(), userID)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{
			"success": false,
			"message": err.Error(),
		})
	}

	if len(bills) <= 0 {
		return c.Status(404).JSON(fiber.Map{
			"success": true,
			"message": "Data kosong, kamu belum membuat split bill",
			"data": bills,
		})
	}

	return c.Status(200).JSON(fiber.Map{
		"success": true,
		"message": "data berhasil didapatkan",
		"data": bills,
	})
}