#include <u.h>
#include <libc.h>

void
main(void)
{
    int i;

    for(i = 0; i < 3; i++)
        print("%d\n", i);
    exits(0);
}
