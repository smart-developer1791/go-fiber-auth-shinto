package main

import (
	"log"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/session"
	"github.com/gofiber/template/html/v2"
	"gorm.io/gorm"
)

type User struct {
	ID        uint   `gorm:"primaryKey"`
	Email     string `gorm:"uniqueIndex;size:255"`
	Phone     string `gorm:"size:20"`
	Password  string `gorm:"size:255"`
	CreatedAt time.Time
}

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type AuthResponse struct {
	Success bool              `json:"success"`
	Message string            `json:"message,omitempty"`
	Errors  []ValidationError `json:"errors,omitempty"`
}

var (
	db    *gorm.DB
	store *session.Store
)

func main() {
	var err error
	db, err = gorm.Open(sqlite.Open("shrine_users.db"), &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect database:", err)
	}

	db.AutoMigrate(&User{})
	seedDemoUser()

	store = session.New(session.Config{
		Expiration:     24 * time.Hour,
		CookieSecure:   false,
		CookieHTTPOnly: true,
	})

	engine := html.New("./templates", ".html")
	app := fiber.New(fiber.Config{
		Views: engine,
	})

	app.Use(logger.New())

	app.Get("/", func(c *fiber.Ctx) error {
		return c.Redirect("/login")
	})

	app.Get("/login", handleLoginPage)
	app.Post("/login", handleLogin)
	app.Get("/register", handleRegisterPage)
	app.Post("/register", handleRegister)
	app.Get("/dashboard", authRequired, handleDashboard)
	app.Post("/logout", handleLogout)

	// Validation endpoints
	app.Post("/validate/email", validateEmail)
	app.Post("/validate/password", validatePassword)

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	log.Printf("🏯 Shinto Shrine Auth running on port %s", port)
	log.Fatal(app.Listen(":" + port))
}

func seedDemoUser() {
	var count int64
	db.Model(&User{}).Count(&count)
	if count == 0 {
		demo := User{
			Email:    "pilgrim@shrine.jp",
			Phone:    "+1 (555) 867-5309",
			Password: "sanctuary123",
		}
		db.Create(&demo)
		log.Println("🌸 Demo user created: pilgrim@shrine.jp / sanctuary123")
		log.Println("📞 Phone: +1 (555) 867-5309")
	}
}

func handleLoginPage(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	if sess.Get("user_id") != nil {
		return c.Redirect("/dashboard")
	}
	return c.Render("login", fiber.Map{})
}

func handleLogin(c *fiber.Ctx) error {
	email := strings.TrimSpace(c.FormValue("email"))
	password := c.FormValue("password")

	var errors []ValidationError

	if email == "" {
		errors = append(errors, ValidationError{Field: "email", Message: "Sacred name required"})
	}
	if password == "" {
		errors = append(errors, ValidationError{Field: "password", Message: "Sacred word required"})
	}

	if len(errors) > 0 {
		return c.JSON(AuthResponse{Success: false, Errors: errors})
	}

	var user User
	result := db.Where("email = ?", email).First(&user)
	if result.Error != nil {
		return c.JSON(AuthResponse{
			Success: false,
			Errors:  []ValidationError{{Field: "email", Message: "Soul not found in sacred records"}},
		})
	}

	if user.Password != password {
		return c.JSON(AuthResponse{
			Success: false,
			Errors:  []ValidationError{{Field: "password", Message: "Sacred word does not match"}},
		})
	}

	sess, _ := store.Get(c)
	sess.Set("user_id", user.ID)
	sess.Set("user_email", user.Email)
	sess.Save()

	return c.JSON(AuthResponse{Success: true, Message: "Welcome to the shrine"})
}

func handleRegisterPage(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	if sess.Get("user_id") != nil {
		return c.Redirect("/dashboard")
	}
	return c.Render("register", fiber.Map{})
}

func handleRegister(c *fiber.Ctx) error {
	email := strings.TrimSpace(c.FormValue("email"))
	password := c.FormValue("password")
	confirmPassword := c.FormValue("confirm_password")

	errors := validateRegistration(email, password, confirmPassword)

	if len(errors) > 0 {
		return c.JSON(AuthResponse{Success: false, Errors: errors})
	}

	var existing User
	if db.Where("email = ?", email).First(&existing).Error == nil {
		return c.JSON(AuthResponse{
			Success: false,
			Errors:  []ValidationError{{Field: "email", Message: "This soul already dwells here"}},
		})
	}

	user := User{
		Email:    email,
		Password: password,
	}
	db.Create(&user)

	sess, _ := store.Get(c)
	sess.Set("user_id", user.ID)
	sess.Set("user_email", user.Email)
	sess.Save()

	return c.JSON(AuthResponse{Success: true, Message: "Your spirit is now bound to the shrine"})
}

func validateRegistration(email, password, confirmPassword string) []ValidationError {
	var errors []ValidationError

	if email == "" {
		errors = append(errors, ValidationError{Field: "email", Message: "Sacred name required"})
	} else if !isValidEmail(email) {
		errors = append(errors, ValidationError{Field: "email", Message: "Invalid spiritual address format"})
	}

	if password == "" {
		errors = append(errors, ValidationError{Field: "password", Message: "Sacred word required"})
	} else {
		pwdStrength := getPasswordStrength(password)
		if pwdStrength < 2 {
			errors = append(errors, ValidationError{Field: "password", Message: "Sacred word lacks spiritual power"})
		}
	}

	if confirmPassword == "" {
		errors = append(errors, ValidationError{Field: "confirm_password", Message: "Please confirm your sacred word"})
	} else if password != confirmPassword {
		errors = append(errors, ValidationError{Field: "confirm_password", Message: "Sacred words do not harmonize"})
	}

	return errors
}

func isValidEmail(email string) bool {
	pattern := `^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`
	matched, _ := regexp.MatchString(pattern, email)
	return matched
}

func getPasswordStrength(password string) int {
	strength := 0
	if len(password) >= 8 {
		strength++
	}
	if len(password) >= 12 {
		strength++
	}

	hasLower, hasUpper, hasDigit, hasSpecial := false, false, false, false
	for _, ch := range password {
		switch {
		case unicode.IsLower(ch):
			hasLower = true
		case unicode.IsUpper(ch):
			hasUpper = true
		case unicode.IsDigit(ch):
			hasDigit = true
		case unicode.IsPunct(ch) || unicode.IsSymbol(ch):
			hasSpecial = true
		}
	}

	if hasLower && hasUpper {
		strength++
	}
	if hasDigit {
		strength++
	}
	if hasSpecial {
		strength++
	}

	return strength
}

func validateEmail(c *fiber.Ctx) error {
	email := strings.TrimSpace(c.FormValue("email"))
	
	if email == "" {
		return c.JSON(fiber.Map{"valid": false, "message": ""})
	}

	if !isValidEmail(email) {
		return c.JSON(fiber.Map{"valid": false, "message": "Invalid spiritual format"})
	}

	var existing User
	if db.Where("email = ?", email).First(&existing).Error == nil {
		return c.JSON(fiber.Map{"valid": false, "message": "Soul already exists"})
	}

	return c.JSON(fiber.Map{"valid": true, "message": "Spirit is pure"})
}

func validatePassword(c *fiber.Ctx) error {
	password := c.FormValue("password")
	strength := getPasswordStrength(password)

	labels := []string{"Mortal", "Weak", "Blessed", "Sacred", "Divine", "Transcendent"}
	label := labels[0]
	if strength < len(labels) {
		label = labels[strength]
	} else {
		label = labels[len(labels)-1]
	}

	return c.JSON(fiber.Map{
		"strength": strength,
		"label":    label,
		"max":      5,
	})
}

func authRequired(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	if sess.Get("user_id") == nil {
		return c.Redirect("/login")
	}
	return c.Next()
}

func handleDashboard(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	email := sess.Get("user_email")
	return c.Render("dashboard", fiber.Map{
		"Email": email,
	})
}

func handleLogout(c *fiber.Ctx) error {
	sess, _ := store.Get(c)
	sess.Destroy()
	return c.Redirect("/login")
}
