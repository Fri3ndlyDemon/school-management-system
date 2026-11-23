package repository

import (
	"database/sql"

	"school-management-system/internal/models"
)

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) CreateUser(user *models.User, hashedPassword string) error {
	return r.db.QueryRow(`
		INSERT INTO users (name, email, password_hash, role, created_at)
		VALUES ($1, $2, $3, $4, NOW())
		RETURNING id, created_at`,
		user.Name, user.Email, hashedPassword, user.Role,
	).Scan(&user.ID, &user.CreatedAt)
}

func (r *UserRepository) GetByEmail(email string) (*models.User, error) {
	u := &models.User{}
	err := r.db.QueryRow(
		`SELECT id, name, email, password_hash, role, created_at FROM users WHERE email = $1`, email,
	).Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	return u, err
}

func (r *UserRepository) GetByID(id int) (*models.User, error) {
	u := &models.User{}
	err := r.db.QueryRow(
		`SELECT id, name, email, password_hash, role, created_at FROM users WHERE id = $1`, id,
	).Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	return u, err
}

func (r *UserRepository) UpdatePassword(id int, hash string) error {
	_, err := r.db.Exec(`UPDATE users SET password_hash = $1 WHERE id = $2`, hash, id)
	return err
}

func (r *UserRepository) CountByRole(role string) (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = $1`, role).Scan(&n)
	return n, err
}

// CountTeachers returns how many of the given ids belong to users with the teacher role.
func (r *UserRepository) CountTeachers(ids []int32) (int, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'teacher' AND id = ANY($1::int[])`, ids).Scan(&n)
	return n, err
}

func (r *UserRepository) List() ([]models.UserLite, error) {
	return r.query(`SELECT id, name, email, role FROM users ORDER BY role, name`)
}

func (r *UserRepository) ListByRole(role string) ([]models.UserLite, error) {
	return r.query(`SELECT id, name, email, role FROM users WHERE role = $1 ORDER BY name`, role)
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
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
