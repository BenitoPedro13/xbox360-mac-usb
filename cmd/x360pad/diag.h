#ifndef X360PAD_DIAG_H
#define X360PAD_DIAG_H

int diag_open(int vid, int pid);
unsigned int diag_get_descriptor(int type, int index, int langid, int len,
                                 unsigned char *buf, int *got);
unsigned int diag_try_open(void);
void diag_close(void);

#endif
