// "모두 동의해요"만 맡는다. 스크립트가 꺼져 있으면 이 줄은 보이지 않고 나머지는 그대로 동작한다.
const all = document.querySelector('#all')
const boxes = [...document.querySelectorAll('input[required]')]
all.closest('label').hidden = false
all.addEventListener('change', () => {
  for (const box of boxes) box.checked = all.checked
})
const sync = () => {
  all.checked = boxes.every(box => box.checked)
}
for (const box of boxes) box.addEventListener('change', sync)
sync()
