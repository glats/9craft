#include <u.h>
#include <libc.h>

void
main(void)
{
	printf("hello\n");
	fprintf(stderr, "bad\n");
	sprintf(0, "x");
}
