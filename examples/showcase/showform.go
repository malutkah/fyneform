package main

import (
	"fyne.io/fyne/v2/widget"
)

import (
	"fyne.io/fyne/v2/container"
)

import (
	"fyne.io/fyne/v2"
)

func (f *ShowForm) onLoad() {

}

func (f *ShowForm) onOpenDialogSelected(file fyne.URIReadCloser, err error) {
	if err != nil || file == nil {
		return
	}
	defer file.Close()
}

func (f *ShowForm) onDeleteDialogAnswered(ok bool) {

}

func (f *ShowForm) onNewItemClicked() {

}

func (f *ShowForm) onOpenItemClicked() {

}

func (f *ShowForm) onDarkItemClicked() {

}

func (f *ShowForm) onDeleteItemClicked() {

}

func (f *ShowForm) onTabsSelected(tab *container.TabItem) {

}

func (f *ShowForm) onCustomerListSelected(id widget.ListItemID) {

}

func (f *ShowForm) onOpenButtonClicked() {

}

func (f *ShowForm) onSaveButtonClicked() {

}
