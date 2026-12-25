package vo

type LocalStrategy struct {
	passwordHash PasswordHash
}

func NewLocalStrategy(
	passwordHash PasswordHash,
) LocalStrategy {
	return LocalStrategy{
		passwordHash: passwordHash,
	}
}

func (s LocalStrategy) PasswordHash() PasswordHash {
	return s.passwordHash
}

func (s LocalStrategy) Equal(other LocalStrategy) bool {
	return s.passwordHash.Equal(other.passwordHash)
}
