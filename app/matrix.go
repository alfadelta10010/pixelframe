//go:build matrix

package main

/*
#include <stdlib.h>
#include <led-matrix-c.h>
*/
import "C"

import (
	"errors"
	"unsafe"
)

type matrix struct {
	m     *C.struct_RGBLedMatrix
	still [2]*C.struct_LedCanvas // for Show; one is on the panel while the other is drawn
	next  int
	slots []*C.struct_LedCanvas
}

// openDisplay starts the panel. It needs root; the library then switches the whole process to
// user dropTo, so nothing after this call runs as root.
func openDisplay(o options, dropTo string) (Display, error) {
	mapping, user := C.CString(o.mapping), C.CString(dropTo) // kept for the life of the process
	opts := (*C.struct_RGBLedMatrixOptions)(C.calloc(1, C.sizeof_struct_RGBLedMatrixOptions))
	rt := (*C.struct_RGBLedRuntimeOptions)(C.calloc(1, C.sizeof_struct_RGBLedRuntimeOptions))
	defer C.free(unsafe.Pointer(opts))
	defer C.free(unsafe.Pointer(rt))

	opts.hardware_mapping = mapping
	opts.rows, opts.cols, opts.chain_length, opts.parallel = panel, panel, 1, 1
	opts.brightness = C.int(o.brightness)
	opts.pwm_bits = C.int(o.pwmBits)
	opts.limit_refresh_rate_hz = C.int(o.refresh)
	opts.show_refresh_rate = C.bool(o.showRefresh)
	opts.disable_busy_waiting = true // leave the single core to the rest of the program
	rt.gpio_slowdown = C.int(o.slowdown)
	rt.do_gpio_init = true
	rt.drop_privileges = 1
	rt.drop_priv_user, rt.drop_priv_group = user, user

	m := C.led_matrix_create_from_options_and_rt_options(opts, rt)
	if m == nil {
		return nil, errors.New("cannot start the panel (is this running as root?)")
	}
	d := &matrix{m: m, slots: make([]*C.struct_LedCanvas, o.turn())}
	for i := range d.still {
		d.still[i] = C.led_matrix_create_offscreen_canvas(m)
	}
	return d, nil
}

func (d *matrix) Show(f *Frame) {
	c := d.still[d.next]
	d.next ^= 1
	fill(c, f)
	C.led_matrix_swap_on_vsync(d.m, c)
}

func (d *matrix) Load(slot int, f *Frame) {
	if d.slots[slot] == nil {
		d.slots[slot] = C.led_matrix_create_offscreen_canvas(d.m) // about 90 KB
	}
	fill(d.slots[slot], f)
}

func (d *matrix) Flip(slot int) { C.led_matrix_swap_on_vsync(d.m, d.slots[slot]) }

func fill(c *C.struct_LedCanvas, f *Frame) {
	C.set_image(c, 0, 0, (*C.uint8_t)(&f[0]), C.size_t(len(f)), panel, panel, 0)
}

func (d *matrix) SetBrightness(percent int) { C.led_matrix_set_brightness(d.m, C.uint8_t(percent)) }

func (d *matrix) Close() { C.led_matrix_delete(d.m) }
