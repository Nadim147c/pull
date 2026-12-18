package widget

import "io"

type StatelessWidget interface{ View() }

type StatefulWidget interface {
	StatelessWidget
	io.Closer
}
