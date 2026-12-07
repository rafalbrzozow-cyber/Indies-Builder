package main

// A small radix-2 FFT, enough to measure how much of each frequency band is
// present in a short slice of sound. Used by the timing check.

import "math"

// fftMag fills dst with the magnitudes of the first len(dst) spectrum bins of
// the given samples (a power-of-two length). The input is not modified.
func fftMag(samples []float64, dst []float64) {
	n := len(samples)
	re := make([]float64, n)
	im := make([]float64, n)
	copy(re, samples)

	// bit reversal
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		ang := -2 * math.Pi / float64(length)
		wr, wi := math.Cos(ang), math.Sin(ang)
		for i := 0; i < n; i += length {
			cr, ci := 1.0, 0.0
			for k := 0; k < length/2; k++ {
				a := i + k
				b := a + length/2
				tr := re[b]*cr - im[b]*ci
				ti := re[b]*ci + im[b]*cr
				re[b] = re[a] - tr
				im[b] = im[a] - ti
				re[a] += tr
				im[a] += ti
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
	for i := range dst {
		if i < n/2 {
			dst[i] = math.Hypot(re[i], im[i])
		} else {
			dst[i] = 0
		}
	}
}
