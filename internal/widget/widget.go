package widget

import "io"

type StatelessWidget interface{ View() }

type StatefulWidget interface {
	StatelessWidget
	io.Closer
}

type statelessWidget struct{ fn func() }

func (s *statelessWidget) View() { s.fn() }

func StatelessWidgetFunc(fn func()) StatelessWidget {
	return &statelessWidget{fn}
}
