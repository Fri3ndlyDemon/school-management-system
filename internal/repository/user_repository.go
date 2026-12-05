package repository

import (
	"database/sql"
	"errors"

	"school-management-system/internal/models"
)

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

const userColumns = `id, name, email, password_hash, role, is_active, must_change_password, created_at`

func scanUser(row *sql.Row) (*models.User, error) {
	u := &models.User{}
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &u.MustChange, &u.CreatedAt)
	return u, err
}

func (r *UserRepository) CreateUser(user *models.User, hashedPassword string, mustChange bool) error {
	return r.db.QueryRow(`
		INSERT INTO users (name, email, password_hash, role, must_change_password, created_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		RETURNING id, created_at`,
		user.Name, user.Email, hashedPassword, user.Role, mustChange,
	).Scan(&user.ID, &user.CreatedAt)
}

func (r *UserRepository) GetByEmail(email string) (*models.User, error) {
	return scanUser(r.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE email = $1`, email))
}

func (r *UserRepository) GetByID(id int) (*models.User, error) {
	return scanUser(r.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (r *UserRepository) UpdateProfile(id int, name, email string) error {
	res, err := r.db.Exec(`UPDATE users SET name = $1, email = $2 WHERE id = $3`, name, email, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *UserRepository) SetActive(id int, active bool) error {
	res, err := r.db.Exec(`UPDATE users SET is_active = $1 WHERE id = $2`, active, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *UserRepository) SetPassword(id int, hash string, mustChange bool) error {
	res, err := r.db.Exec(`UPDATE users SET password_hash = $1, must_change_password = $2 WHERE id = $3`, hash, mustChange, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *UserRepository) CountByRole(role string) (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = $1`, role).Scan(&n)
	return n, err
}

func (r *UserRepository) CountActiveAdmins() (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active`).Scan(&n)
	return n, err
}

// CountTeachers returns how many of the given ids belong to active teachers.
func (r *UserRepository) CountTeachers(ids []int32) (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'teacher' AND is_active AND id = ANY($1::int[])`, ids).Scan(&n)
	return n, err
}

// SessionStatus is checked on every request so deactivated users are cut off immediately.
func (r *UserRepository) SessionStatus(id int) (active, mustChange bool, err error) {
	err = r.db.QueryRow(`SELECT is_active, must_change_password FROM users WHERE id = $1`, id).Scan(&active, &mustChange)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return
}

// List returns every user (admin overview).
func (r *UserRepository) List() ([]models.UserLite, error) {
	return r.query(`SELECT id, name, email, role, is_active FROM users ORDER BY role, name`)
}

// ListByRole returns only active users, for dropdowns.
func (r *UserRepository) ListByRole(role string) ([]models.UserLite, error) {
	return r.query(`SELECT id, name, email, role, is_active FROM users WHERE role = $1 AND is_active ORDER BY name`, role)
}

func (r *UserRepository) query(q string, args ...any) ([]models.UserLite, error) {
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.UserLite
	for rows.Next() {
		var u models.UserLite
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Active); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
