package fancyfs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDetailsForFolder_nil(t *testing.T) {
	ff, err := DetailsForFolder(nil)

	assert.Nil(t, ff)
	assert.Nil(t, err)
}
